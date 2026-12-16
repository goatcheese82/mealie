package api

import (
	"bytes"
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/google/uuid"
)

// userImageAddress returns the address of the picture of a user, or nil
// when the user has no picture.
func userImageAddress(id uuid.UUID, version *string) *string {
	if version == nil {
		return nil
	}
	address := "/api/v1/users/" + id.String() + "/image.webp?v=" + *version
	return &address
}

func (h *handlers) registerUserImages(a huma.API) {
	tags := []string{"Me"}

	type uploadInput struct {
		RawBody huma.MultipartFormFiles[ImageUploadForm]
	}
	huma.Register(a, huma.Operation{
		OperationID: "set-my-image", Method: http.MethodPut, Path: "/api/v1/me/image",
		Summary: "Set your picture",
		Description: "Send a multipart form with the image in the field \"file\", at most 20 MB. " +
			"The server keeps it as a square WebP file of 256 pixels and replaces the picture you had.",
		Tags: tags, Security: signedIn, MaxBodyBytes: maxImageBytes,
		Errors: []int{
			http.StatusUnauthorized, http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity,
			http.StatusServiceUnavailable,
		},
	}, func(ctx context.Context, in *uploadInput) (*userOutput, error) {
		p, err := principal(ctx)
		if err != nil {
			return nil, err
		}
		file := in.RawBody.Data().File
		defer file.Close()
		if _, err := h.Avatars.Set(ctx, p.User.ID, file); err != nil {
			return nil, h.fail(ctx, "set my image", err)
		}
		out, err := h.userOut(ctx, p.User)
		if err != nil {
			return nil, h.fail(ctx, "set my image", err)
		}
		return &userOutput{Body: out}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "delete-my-image", Method: http.MethodDelete, Path: "/api/v1/me/image",
		Summary: "Remove your picture", Tags: tags, Security: signedIn, DefaultStatus: http.StatusNoContent,
		Errors: []int{http.StatusUnauthorized},
	}, func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		p, err := principal(ctx)
		if err != nil {
			return nil, err
		}
		if err := h.Avatars.Delete(ctx, p.User.ID); err != nil {
			return nil, h.fail(ctx, "delete my image", err)
		}
		return nil, nil
	})

	type imageInput struct {
		ID uuid.UUID `path:"id"`
		V  string    `query:"v" doc:"The version of the picture. With it, the response can be cached for a year."`
	}
	huma.Register(a, huma.Operation{
		OperationID: "get-user-image", Method: http.MethodGet, Path: "/api/v1/users/{id}/image.webp",
		Summary:     "Get the picture of a user",
		Description: "The address is in the image field of the user. Only the people of the group of the user can read it.",
		Tags:        tags, Security: signedIn, Errors: []int{http.StatusUnauthorized, http.StatusNotFound},
		Responses: binary("The picture", "image/webp"),
	}, func(ctx context.Context, in *imageInput) (*huma.StreamResponse, error) {
		p, err := principal(ctx)
		if err != nil {
			return nil, err
		}
		img, err := h.Avatars.Get(ctx, p.User.GroupID, in.ID)
		if err != nil {
			return nil, h.fail(ctx, "get user image", err)
		}
		return &huma.StreamResponse{Body: func(hc huma.Context) {
			r, w := humago.Unwrap(hc)
			hd := w.Header()
			hd.Set("ETag", `"`+img.Version+`"`)
			hd.Set("X-Content-Type-Options", "nosniff")
			hd.Set("Content-Type", "image/webp")
			if in.V == img.Version {
				hd.Set("Cache-Control", "private, max-age=31536000, immutable")
			} else {
				hd.Set("Cache-Control", "private, no-cache")
			}
			http.ServeContent(w, r, "image.webp", img.UpdatedAt, bytes.NewReader(img.Data))
		}}, nil
	})
}
