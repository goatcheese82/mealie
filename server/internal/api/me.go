package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/auth"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// APITokenOut is an API token without its secret.
type APITokenOut struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
}

type userOutput struct {
	Body UserOut
}

func (h *handlers) registerMe(a huma.API) {
	tags := []string{"Me"}

	huma.Register(a, huma.Operation{
		OperationID: "get-me", Method: http.MethodGet, Path: "/api/v1/me",
		Summary: "The signed-in user", Tags: tags, Security: signedIn, Errors: []int{http.StatusUnauthorized},
	}, func(ctx context.Context, _ *struct{}) (*userOutput, error) {
		p, err := principal(ctx)
		if err != nil {
			return nil, err
		}
		out, err := h.userOut(ctx, p.User)
		if err != nil {
			return nil, h.fail(ctx, "get me", err)
		}
		return &userOutput{Body: out}, nil
	})

	type profileInput struct {
		Body struct {
			Email    string `json:"email" format:"email" maxLength:"254"`
			Username string `json:"username" pattern:"^[A-Za-z0-9._-]{2,64}$"`
			FullName string `json:"fullName,omitempty" maxLength:"128"`
		}
	}
	huma.Register(a, huma.Operation{
		OperationID: "update-me", Method: http.MethodPut, Path: "/api/v1/me",
		Summary: "Update your profile", Tags: tags, Security: signedIn,
		Errors: []int{http.StatusUnauthorized, http.StatusConflict},
	}, func(ctx context.Context, in *profileInput) (*userOutput, error) {
		p, err := principal(ctx)
		if err != nil {
			return nil, err
		}
		u, err := h.Auth.UpdateProfile(ctx, p.User.ID, strings.TrimSpace(in.Body.FullName), strings.TrimSpace(in.Body.Email), in.Body.Username)
		if err != nil {
			return nil, h.fail(ctx, "update me", err)
		}
		out, err := h.userOut(ctx, u)
		if err != nil {
			return nil, h.fail(ctx, "update me", err)
		}
		return &userOutput{Body: out}, nil
	})

	type passwordInput struct {
		Body struct {
			Current string `json:"current" minLength:"1" maxLength:"256"`
			New     string `json:"new" minLength:"8" maxLength:"72"`
		}
	}
	huma.Register(a, huma.Operation{
		OperationID: "change-password", Method: http.MethodPost, Path: "/api/v1/me/password",
		Summary: "Change your password", Description: "Checks the current password, sets the new one and signs out your other sessions.",
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusNoContent,
		Errors: []int{http.StatusUnauthorized, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *passwordInput) (*struct{}, error) {
		p, err := principal(ctx)
		if err != nil {
			return nil, err
		}
		if err := h.Auth.ChangePassword(ctx, p, in.Body.Current, in.Body.New); err != nil {
			if errors.Is(err, auth.ErrInvalidCredentials) {
				return nil, huma.Error422UnprocessableEntity("The current password is wrong.")
			}
			return nil, h.fail(ctx, "change password", err)
		}
		return nil, nil
	})

	type tokensOutput struct {
		Body []APITokenOut
	}
	huma.Register(a, huma.Operation{
		OperationID: "list-api-tokens", Method: http.MethodGet, Path: "/api/v1/me/tokens",
		Summary: "List your API tokens", Tags: tags, Security: signedIn, Errors: []int{http.StatusUnauthorized},
	}, func(ctx context.Context, _ *struct{}) (*tokensOutput, error) {
		p, err := principal(ctx)
		if err != nil {
			return nil, err
		}
		rows, err := h.Store.ListAPITokens(ctx, p.User.ID)
		if err != nil {
			return nil, h.fail(ctx, "list tokens", err)
		}
		out := &tokensOutput{Body: []APITokenOut{}}
		for _, r := range rows {
			out.Body = append(out.Body, APITokenOut{ID: r.ID, Name: r.Name, LastUsedAt: r.LastUsedAt, CreatedAt: r.CreatedAt})
		}
		return out, nil
	})

	type createTokenInput struct {
		Body struct {
			Name string `json:"name" minLength:"1" maxLength:"64"`
		}
	}
	type createTokenOutput struct {
		Body struct {
			APITokenOut
			Token string `json:"token" doc:"The token value. It is shown only once."`
		}
	}
	huma.Register(a, huma.Operation{
		OperationID: "create-api-token", Method: http.MethodPost, Path: "/api/v1/me/tokens",
		Summary: "Create an API token", Tags: tags, Security: signedIn, DefaultStatus: http.StatusCreated,
		Errors: []int{http.StatusUnauthorized, http.StatusConflict},
	}, func(ctx context.Context, in *createTokenInput) (*createTokenOutput, error) {
		p, err := principal(ctx)
		if err != nil {
			return nil, err
		}
		row, token, err := h.Auth.CreateAPIToken(ctx, p.User.ID, in.Body.Name)
		if err != nil {
			return nil, h.fail(ctx, "create token", err)
		}
		out := &createTokenOutput{}
		out.Body.APITokenOut = APITokenOut{ID: row.ID, Name: row.Name, LastUsedAt: row.LastUsedAt, CreatedAt: row.CreatedAt}
		out.Body.Token = token
		return out, nil
	})

	type idInput struct {
		ID uuid.UUID `path:"id"`
	}
	huma.Register(a, huma.Operation{
		OperationID: "delete-api-token", Method: http.MethodDelete, Path: "/api/v1/me/tokens/{id}",
		Summary: "Delete an API token", Tags: tags, Security: signedIn, DefaultStatus: http.StatusNoContent,
		Errors: []int{http.StatusUnauthorized, http.StatusNotFound},
	}, func(ctx context.Context, in *idInput) (*struct{}, error) {
		p, err := principal(ctx)
		if err != nil {
			return nil, err
		}
		n, err := h.Store.DeleteAPIToken(ctx, store.DeleteAPITokenParams{ID: in.ID, UserID: p.User.ID})
		if err != nil {
			return nil, h.fail(ctx, "delete token", err)
		}
		if n == 0 {
			return nil, huma.Error404NotFound("Not found.")
		}
		return nil, nil
	})
}
