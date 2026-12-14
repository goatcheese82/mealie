package api

import (
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/recipezip"
)

// RecipeFileForm is the form that imports a recipe file.
type RecipeFileForm struct {
	// The part's own content type is not checked: the server reads the file itself.
	File huma.FormFile `form:"file" contentType:"application/octet-stream" required:"true" doc:"A recipe file: the zip or the JSON file that the export of a recipe gives, or a recipe zip file from Mealie 3"`
}

// importRecipeFile saves the recipe that load gives, for the signed-in user.
func (h *handlers) importRecipeFile(ctx context.Context, op string, load func(who recipes.Actor, create bool) (recipezip.Result, error)) (*recipeImportOutput, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	who, err := actor(ctx)
	if err != nil {
		return nil, err
	}
	res, err := load(who, canOrganize(p.User))
	if err != nil {
		return nil, h.fail(ctx, op, err)
	}
	out := &recipeImportOutput{Body: RecipeImportOut{Recipe: recipeOut(res.Recipe), Warnings: make([]string, 0, len(res.Warnings))}}
	for _, w := range res.Warnings {
		out.Body.Warnings = append(out.Body.Warnings, string(w))
	}
	return out, nil
}

func (h *handlers) registerRecipeFiles(a huma.API) {
	tags := []string{"Recipes"}

	type exportInput struct {
		ID   uuid.UUID `path:"id"`
		File string    `path:"file" enum:"recipe.zip,recipe.json" doc:"recipe.zip: an archive with recipe.json, the picture and the attached files. recipe.json: only recipe.json."`
	}
	huma.Register(a, huma.Operation{
		OperationID: "export-recipe", Method: http.MethodGet, Path: "/api/v1/recipes/{id}/export/{file}",
		Summary: "Export a recipe as a file",
		Description: "The file has all of the recipe, so another Mealie server can import it with POST /api/v1/recipes/import/file. " +
			"It names the tags, categories, tools, units and foods of the recipe, because their ids are different on each server. " +
			"It does not have the comments and the owner of the recipe.",
		Tags: tags, Security: signedIn, Errors: readErrors,
		Responses: binary("The recipe file", "application/zip", "application/json"),
	}, func(ctx context.Context, in *exportInput) (*huma.StreamResponse, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		asZip := in.File != "recipe.json"
		e, err := h.RecipeFiles.Export(ctx, who, in.ID, asZip)
		if err != nil {
			return nil, h.fail(ctx, "export recipe", err)
		}
		return &huma.StreamResponse{Body: func(hctx huma.Context) {
			defer e.Close()
			contentType, ext := "application/zip", ".zip"
			if !asZip {
				contentType, ext = "application/json", ".json"
			}
			hctx.SetHeader("Content-Type", contentType)
			hctx.SetHeader("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": e.Slug + ext}))
			hctx.SetHeader("Cache-Control", "private, no-store")
			hctx.SetHeader("X-Content-Type-Options", "nosniff")
			var err error
			if asZip {
				err = e.WriteZip(hctx.BodyWriter())
			} else {
				enc := json.NewEncoder(hctx.BodyWriter())
				enc.SetIndent("", "  ")
				err = enc.Encode(e.Document)
			}
			if err != nil && hctx.Context().Err() == nil {
				// The status is sent, so the client gets a file that is cut off.
				h.Log.ErrorContext(hctx.Context(), "request failed", "op", "write recipe export", "recipe", in.ID, "error", err)
			}
		}}, nil
	})

	type importInput struct {
		RawBody huma.MultipartFormFiles[RecipeFileForm]
	}
	huma.Register(a, huma.Operation{
		OperationID: "import-recipe-file", Method: http.MethodPost, Path: "/api/v1/recipes/import/file",
		Summary: "Import a recipe from a recipe file",
		Description: "Send a multipart form with the file in the field \"file\", at most 256 MB. The file is the zip or the JSON file from GET /api/v1/recipes/{id}/export/{file}, " +
			"or a recipe zip file from Mealie 3. You own the new recipe, and it belongs to your household.\n\n" +
			"The names in the file find the tags, categories, tools, units and foods of your group. When you can edit reference data, a name that your group does not have becomes a new item. " +
			"When you cannot, a tag, category or tool is left out, and an ingredient line with such a unit or food is saved as text. " +
			"A line that uses another recipe as its ingredient keeps that link only when your group has a recipe with the same slug and name.\n\n" +
			"The recipe is saved also when its picture or an attached file cannot be saved. warnings tells you about that.",
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusCreated, MaxBodyBytes: recipezip.MaxArchiveBytes + (1 << 20),
		Errors: []int{http.StatusUnauthorized, http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *importInput) (*recipeImportOutput, error) {
		file := in.RawBody.Data().File
		defer file.Close()
		return h.importRecipeFile(ctx, "import recipe file", func(who recipes.Actor, create bool) (recipezip.Result, error) {
			// A zip file starts with the letters PK.
			head := make([]byte, 2)
			if n, _ := file.ReadAt(head, 0); n == 2 && string(head) == "PK" {
				ar, err := recipezip.Open(file, file.Size)
				if err != nil {
					return recipezip.Result{}, err
				}
				return h.RecipeFiles.Import(ctx, who, ar, create)
			}
			if file.Size > recipezip.MaxDocumentBytes {
				return recipezip.Result{}, recipezip.ErrTooLarge
			}
			data, err := io.ReadAll(io.LimitReader(file, recipezip.MaxDocumentBytes))
			if err != nil {
				return recipezip.Result{}, err
			}
			d, err := recipezip.ParseDocument(data)
			if err != nil {
				return recipezip.Result{}, err
			}
			return h.RecipeFiles.ImportDocument(ctx, who, d, create)
		})
	})
}
