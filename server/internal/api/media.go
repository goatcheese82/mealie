package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/media"
	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// The largest uploads the server reads.
const (
	maxImageBytes = 20 << 20
	maxAssetBytes = 50 << 20
)

// RecipeImageOut has the addresses of a recipe's image. Each address
// changes when the image changes, so a client can cache the files.
type RecipeImageOut struct {
	Original string `json:"original" doc:"At most 2048 pixels wide and high" example:"/api/v1/recipes/018f…/images/original.webp?v=mb1x2k"`
	Medium   string `json:"medium" doc:"At most 1024 pixels wide and high"`
	Small    string `json:"small" doc:"At most 640 pixels wide and high"`
}

func recipeImageOut(id uuid.UUID, version *string) *RecipeImageOut {
	if version == nil {
		return nil
	}
	address := func(size media.Size) string {
		return "/api/v1/recipes/" + id.String() + "/images/" + string(size) + ".webp?v=" + *version
	}
	return &RecipeImageOut{Original: address(media.Original), Medium: address(media.Medium), Small: address(media.Small)}
}

// RecipeAssetOut is a file attached to a recipe.
type RecipeAssetOut struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	FileName    string    `json:"fileName" doc:"The name the file has when you download it"`
	ContentType string    `json:"contentType" example:"application/pdf"`
	SizeBytes   int64     `json:"sizeBytes"`
	URL         string    `json:"url" doc:"Where to download the file"`
	CreatedAt   time.Time `json:"createdAt"`
}

func recipeAssetOut(a store.RecipeAsset) RecipeAssetOut {
	return RecipeAssetOut{
		ID: a.ID, Name: a.Name, FileName: a.FileName, ContentType: media.ContentType(a.FileName), SizeBytes: a.SizeBytes,
		URL:       "/api/v1/recipes/" + a.RecipeID.String() + "/assets/" + a.ID.String(),
		CreatedAt: a.CreatedAt,
	}
}

// ImageUploadForm is the form that sets a recipe's image.
type ImageUploadForm struct {
	// The part's own content type is not checked: the server reads the file itself.
	File huma.FormFile `form:"file" contentType:"application/octet-stream" required:"true" doc:"A JPEG, PNG, WebP, GIF, TIFF, HEIC or AVIF image"`
}

// AssetUploadForm is the form that attaches a file to a recipe.
type AssetUploadForm struct {
	File huma.FormFile `form:"file" contentType:"application/octet-stream" required:"true" doc:"The file"`
	Name string        `form:"name" required:"false" maxLength:"128" doc:"What people see. Leave out to use the file name."`
}

// mediaRead opens a picture or a file of a recipe for the person who
// asks. A person of the group of the recipe reads it. Every other person,
// signed in or not, reads it when the recipe is public. A person who is
// not signed in and asks for a recipe that is not public gets 401, and
// not 404, so that the web app can send the person to the sign-in page.
func mediaRead(ctx context.Context, open func(who recipes.Actor) (recipes.File, error)) (recipes.File, error) {
	who, signInErr := actor(ctx)
	if signInErr == nil {
		f, err := open(who)
		if !errors.Is(err, recipes.ErrNotFound) {
			return f, err
		}
	}
	f, err := open(recipes.Actor{Visitor: true})
	if errors.Is(err, recipes.ErrNotFound) && signInErr != nil {
		return recipes.File{}, signInErr
	}
	return f, err
}

// binary describes a response that is a file.
func binary(description string, contentTypes ...string) map[string]*huma.Response {
	content := map[string]*huma.MediaType{}
	for _, t := range contentTypes {
		content[t] = &huma.MediaType{Schema: &huma.Schema{Type: huma.TypeString, Format: "binary"}}
	}
	return map[string]*huma.Response{"200": {Description: description, Content: content}}
}

// sendFile sends a stored file. It answers range requests, and it
// answers 304 when the client already has this version.
func sendFile(f recipes.File, name string, header func(h http.Header)) *huma.StreamResponse {
	return &huma.StreamResponse{Body: func(ctx huma.Context) {
		defer f.Close()
		r, w := humago.Unwrap(ctx)
		h := w.Header()
		h.Set("ETag", `"`+f.Version+`"`)
		h.Set("X-Content-Type-Options", "nosniff")
		header(h)
		http.ServeContent(w, r, name, f.ModTime, f)
	}}
}

func (h *handlers) registerRecipeMedia(a huma.API) {
	tags := []string{"Recipes"}
	type imageInput struct {
		ID   uuid.UUID `path:"id"`
		File string    `path:"file" enum:"original.webp,medium.webp,small.webp"`
		V    string    `query:"v" doc:"The image version. With it, the response can be cached for a year."`
	}
	type uploadImageInput struct {
		ID      uuid.UUID `path:"id"`
		RawBody huma.MultipartFormFiles[ImageUploadForm]
	}
	type imageOutput struct{ Body RecipeImageOut }
	type assetPath struct {
		ID      uuid.UUID `path:"id"`
		AssetID uuid.UUID `path:"assetId"`
	}
	type uploadAssetInput struct {
		ID      uuid.UUID `path:"id"`
		RawBody huma.MultipartFormFiles[AssetUploadForm]
	}
	type assetOutput struct{ Body RecipeAssetOut }
	uploadErrors := []int{
		http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound,
		http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity,
	}

	huma.Register(a, huma.Operation{
		OperationID: "get-recipe-image", Method: http.MethodGet, Path: "/api/v1/recipes/{id}/images/{file}",
		Summary: "Get a recipe's image", Description: "The addresses are in the recipe's image field. The image of a public recipe needs no sign-in.",
		Tags: tags, Security: signedIn, Errors: readErrors, Responses: binary("The image", "image/webp"),
	}, func(ctx context.Context, in *imageInput) (*huma.StreamResponse, error) {
		size, _ := media.ParseSize(in.File[:len(in.File)-len(".webp")])
		f, err := mediaRead(ctx, func(who recipes.Actor) (recipes.File, error) {
			return h.Recipes.Image(ctx, who, in.ID, size)
		})
		if err != nil {
			return nil, h.fail(ctx, "get recipe image", err)
		}
		return sendFile(f, in.File, func(hd http.Header) {
			hd.Set("Content-Type", "image/webp")
			if in.V == f.Version {
				hd.Set("Cache-Control", "private, max-age=31536000, immutable")
			} else {
				hd.Set("Cache-Control", "private, no-cache")
			}
		}), nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "set-recipe-image", Method: http.MethodPut, Path: "/api/v1/recipes/{id}/image",
		Summary: "Set a recipe's image",
		Description: "Needs permission to edit the recipe. Send a multipart form with the image in the field \"file\", at most 20 MB. " +
			"The server keeps it as WebP in three sizes and replaces the image the recipe had.",
		Tags: tags, Security: signedIn, MaxBodyBytes: maxImageBytes, Errors: append([]int{http.StatusServiceUnavailable}, uploadErrors...),
	}, func(ctx context.Context, in *uploadImageInput) (*imageOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		file := in.RawBody.Data().File
		defer file.Close()
		version, err := h.Recipes.SetImage(ctx, who, in.ID, file)
		if err != nil {
			return nil, h.fail(ctx, "set recipe image", err)
		}
		return &imageOutput{Body: *recipeImageOut(in.ID, &version)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "delete-recipe-image", Method: http.MethodDelete, Path: "/api/v1/recipes/{id}/image",
		Summary: "Remove a recipe's image", Description: "Needs permission to edit the recipe.",
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusNoContent,
		Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound},
	}, func(ctx context.Context, in *idPath) (*struct{}, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		if err := h.Recipes.DeleteImage(ctx, who, in.ID); err != nil {
			return nil, h.fail(ctx, "delete recipe image", err)
		}
		return nil, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "add-recipe-asset", Method: http.MethodPost, Path: "/api/v1/recipes/{id}/assets",
		Summary: "Attach a file to a recipe",
		Description: "Needs permission to edit the recipe. Send a multipart form with the file in the field \"file\", at most 50 MB. " +
			"A recipe can have 50 files.",
		Tags: tags, Security: signedIn, MaxBodyBytes: maxAssetBytes, DefaultStatus: http.StatusCreated, Errors: uploadErrors,
	}, func(ctx context.Context, in *uploadAssetInput) (*assetOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		form := in.RawBody.Data()
		defer form.File.Close()
		asset, err := h.Recipes.AddAsset(ctx, who, in.ID, form.Name, form.File.Filename, form.File)
		if err != nil {
			return nil, h.fail(ctx, "add recipe asset", err)
		}
		return &assetOutput{Body: recipeAssetOut(asset)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "get-recipe-asset", Method: http.MethodGet, Path: "/api/v1/recipes/{id}/assets/{assetId}",
		Summary:     "Download a file of a recipe",
		Description: "Bitmap images are sent to show in a page. Every other file is sent as a download. A file of a public recipe needs no sign-in.",
		Tags:        tags, Security: signedIn, Errors: readErrors, Responses: binary("The file", "application/octet-stream"),
	}, func(ctx context.Context, in *assetPath) (*huma.StreamResponse, error) {
		var asset store.RecipeAsset
		f, err := mediaRead(ctx, func(who recipes.Actor) (recipes.File, error) {
			var (
				f   recipes.File
				err error
			)
			asset, f, err = h.Recipes.Asset(ctx, who, in.ID, in.AssetID)
			return f, err
		})
		if err != nil {
			return nil, h.fail(ctx, "get recipe asset", err)
		}
		return sendFile(f, asset.FileName, func(hd http.Header) {
			assetHeaders(hd, asset)
			// The file of an asset never changes.
			hd.Set("Cache-Control", "private, max-age=31536000, immutable")
		}), nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "delete-recipe-asset", Method: http.MethodDelete, Path: "/api/v1/recipes/{id}/assets/{assetId}",
		Summary: "Remove a file from a recipe", Description: "Needs permission to edit the recipe.",
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusNoContent,
		Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound},
	}, func(ctx context.Context, in *assetPath) (*struct{}, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		if err := h.Recipes.DeleteAsset(ctx, who, in.ID, in.AssetID); err != nil {
			return nil, h.fail(ctx, "delete recipe asset", err)
		}
		return nil, nil
	})
}
