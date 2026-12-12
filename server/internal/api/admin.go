package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/goatcheese82/mealie/server/internal/store"
)

// AdminUserOut is a user as an instance admin sees them.
type AdminUserOut struct {
	MemberOut
	GroupID     uuid.UUID `json:"groupId"`
	HouseholdID uuid.UUID `json:"householdId"`
	AuthMethod  string    `json:"authMethod" enum:"password,ldap,oidc"`
	CreatedAt   time.Time `json:"createdAt"`
}

func isAdmin(u store.User) bool { return u.IsAdmin }

func (h *handlers) registerAdmin(a huma.API) {
	tags := []string{"Admin"}

	type usersOutput struct {
		Body []AdminUserOut
	}
	huma.Register(a, huma.Operation{
		OperationID: "admin-list-users", Method: http.MethodGet, Path: "/api/v1/admin/users",
		Summary: "All users", Tags: tags, Security: signedIn, Errors: []int{http.StatusUnauthorized, http.StatusForbidden},
	}, func(ctx context.Context, _ *struct{}) (*usersOutput, error) {
		if _, err := signedInWith(ctx, isAdmin); err != nil {
			return nil, err
		}
		users, err := h.Store.ListUsers(ctx)
		if err != nil {
			return nil, h.fail(ctx, "admin list users", err)
		}
		out := &usersOutput{Body: []AdminUserOut{}}
		for _, u := range users {
			out.Body = append(out.Body, AdminUserOut{MemberOut: memberOut(u), GroupID: u.GroupID, HouseholdID: u.HouseholdID, AuthMethod: u.AuthMethod, CreatedAt: u.CreatedAt})
		}
		return out, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "admin-unlock-user", Method: http.MethodPost, Path: "/api/v1/admin/users/{id}/unlock",
		Summary: "Unlock a user", Description: "Clears failed logins and the lock.",
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusNoContent,
		Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound},
	}, func(ctx context.Context, in *idPath) (*struct{}, error) {
		if _, err := signedInWith(ctx, isAdmin); err != nil {
			return nil, err
		}
		if err := h.userExists(ctx, in.ID); err != nil {
			return nil, err
		}
		if err := h.Store.ResetFailedLogins(ctx, in.ID); err != nil {
			return nil, h.fail(ctx, "admin unlock", err)
		}
		return nil, nil
	})

	type resetLinkOutput struct {
		Body struct {
			Link string `json:"link" doc:"One-time password reset link to give to the user"`
		}
	}
	huma.Register(a, huma.Operation{
		OperationID: "admin-create-reset-link", Method: http.MethodPost, Path: "/api/v1/admin/users/{id}/reset-link",
		Summary: "Make a password reset link", Description: "For instances without email. Give the link to the user.",
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusCreated,
		Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound},
	}, func(ctx context.Context, in *idPath) (*resetLinkOutput, error) {
		if _, err := signedInWith(ctx, isAdmin); err != nil {
			return nil, err
		}
		if err := h.userExists(ctx, in.ID); err != nil {
			return nil, err
		}
		link, err := h.Auth.CreateResetLink(ctx, in.ID)
		if err != nil {
			return nil, h.fail(ctx, "admin reset link", err)
		}
		out := &resetLinkOutput{}
		out.Body.Link = link
		return out, nil
	})
}

func (h *handlers) userExists(ctx context.Context, id uuid.UUID) error {
	_, err := h.Store.GetUser(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return huma.Error404NotFound("Not found.")
	}
	if err != nil {
		return h.fail(ctx, "get user", err)
	}
	return nil
}
