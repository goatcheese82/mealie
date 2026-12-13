package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/goatcheese82/mealie/server/internal/auth"
	"github.com/goatcheese82/mealie/server/internal/slug"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// InviteOut is a live invite to a household.
type InviteOut struct {
	ID        uuid.UUID `json:"id"`
	UsesLeft  int       `json:"usesLeft"`
	Email     *string   `json:"email,omitempty" doc:"Only this address can use the invite"`
	ExpiresAt time.Time `json:"expiresAt"`
	CreatedAt time.Time `json:"createdAt"`
}

type householdOutput struct {
	Body HouseholdOut
}

type idPath struct {
	ID uuid.UUID `path:"id"`
}

func canManageHousehold(u store.User) bool { return u.IsAdmin || u.CanManageHousehold }
func canInvite(u store.User) bool          { return u.IsAdmin || u.CanManageHousehold || u.CanInvite }
func canManageGroup(u store.User) bool     { return u.IsAdmin || u.CanManageGroup }

// signedInWith returns the principal when check allows the user, and 401 or 403 otherwise.
func signedInWith(ctx context.Context, check func(store.User) bool) (auth.Principal, error) {
	p, err := principal(ctx)
	if err != nil {
		return p, err
	}
	if !check(p.User) {
		return p, errForbidden
	}
	return p, nil
}

func (h *handlers) registerHouseholds(a huma.API) {
	tags := []string{"Households"}

	huma.Register(a, huma.Operation{
		OperationID: "get-my-household", Method: http.MethodGet, Path: "/api/v1/households/self",
		Summary: "Your household", Tags: tags, Security: signedIn, Errors: []int{http.StatusUnauthorized},
	}, func(ctx context.Context, _ *struct{}) (*householdOutput, error) {
		p, err := principal(ctx)
		if err != nil {
			return nil, err
		}
		hh, err := h.Store.GetHousehold(ctx, store.GetHouseholdParams{ID: p.User.HouseholdID, GroupID: p.User.GroupID})
		if err != nil {
			return nil, h.fail(ctx, "get household", err)
		}
		return &householdOutput{Body: householdOut(hh)}, nil
	})

	type updateHouseholdInput struct {
		Body struct {
			Name            string `json:"name" minLength:"1" maxLength:"64"`
			Private         bool   `json:"private"`
			LockRecipeEdits bool   `json:"lockRecipeEdits"`
			FirstDayOfWeek  int    `json:"firstDayOfWeek" minimum:"0" maximum:"6"`
		}
	}
	huma.Register(a, huma.Operation{
		OperationID: "update-my-household", Method: http.MethodPut, Path: "/api/v1/households/self",
		Summary: "Update your household", Description: "Needs the manage household permission.",
		Tags: tags, Security: signedIn, Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusConflict},
	}, func(ctx context.Context, in *updateHouseholdInput) (*householdOutput, error) {
		p, err := signedInWith(ctx, canManageHousehold)
		if err != nil {
			return nil, err
		}
		hh, err := h.Store.UpdateHousehold(ctx, store.UpdateHouseholdParams{
			ID: p.User.HouseholdID, GroupID: p.User.GroupID, Name: strings.TrimSpace(in.Body.Name),
			Private: in.Body.Private, LockRecipeEdits: in.Body.LockRecipeEdits, FirstDayOfWeek: int16(in.Body.FirstDayOfWeek),
		})
		if err != nil {
			return nil, h.fail(ctx, "update household", auth.MapUnique(err))
		}
		return &householdOutput{Body: householdOut(hh)}, nil
	})

	type membersOutput struct {
		Body []MemberOut
	}
	huma.Register(a, huma.Operation{
		OperationID: "list-household-members", Method: http.MethodGet, Path: "/api/v1/households/self/members",
		Summary: "Members of your household", Tags: tags, Security: signedIn, Errors: []int{http.StatusUnauthorized},
	}, func(ctx context.Context, _ *struct{}) (*membersOutput, error) {
		p, err := principal(ctx)
		if err != nil {
			return nil, err
		}
		users, err := h.Store.ListHouseholdMembers(ctx, store.ListHouseholdMembersParams{HouseholdID: p.User.HouseholdID, GroupID: p.User.GroupID})
		if err != nil {
			return nil, h.fail(ctx, "list members", err)
		}
		out := &membersOutput{Body: []MemberOut{}}
		for _, u := range users {
			out.Body = append(out.Body, memberOut(u))
		}
		return out, nil
	})

	type memberPermissionsInput struct {
		ID   uuid.UUID `path:"id"`
		Body struct {
			ManageHousehold bool `json:"manageHousehold"`
			Invite          bool `json:"invite"`
			Organize        bool `json:"organize"`
		}
	}
	type memberOutput struct {
		Body MemberOut
	}
	huma.Register(a, huma.Operation{
		OperationID: "set-member-permissions", Method: http.MethodPut, Path: "/api/v1/households/self/members/{id}/permissions",
		Summary: "Set a member's permissions", Description: "Needs the manage household permission. You cannot change your own permissions.",
		Tags: tags, Security: signedIn, Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound},
	}, func(ctx context.Context, in *memberPermissionsInput) (*memberOutput, error) {
		p, err := signedInWith(ctx, canManageHousehold)
		if err != nil {
			return nil, err
		}
		if in.ID == p.User.ID {
			return nil, huma.Error403Forbidden("You cannot change your own permissions.")
		}
		u, err := h.Store.SetMemberPermissions(ctx, store.SetMemberPermissionsParams{
			ID: in.ID, HouseholdID: p.User.HouseholdID, GroupID: p.User.GroupID,
			CanManageHousehold: in.Body.ManageHousehold, CanInvite: in.Body.Invite, CanOrganize: in.Body.Organize,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, huma.Error404NotFound("Not found.")
		}
		if err != nil {
			return nil, h.fail(ctx, "set permissions", err)
		}
		return &memberOutput{Body: memberOut(u)}, nil
	})

	type invitesOutput struct {
		Body []InviteOut
	}
	huma.Register(a, huma.Operation{
		OperationID: "list-invites", Method: http.MethodGet, Path: "/api/v1/households/self/invites",
		Summary: "Live invites to your household", Description: "Needs the invite permission.",
		Tags: tags, Security: signedIn, Errors: []int{http.StatusUnauthorized, http.StatusForbidden},
	}, func(ctx context.Context, _ *struct{}) (*invitesOutput, error) {
		p, err := signedInWith(ctx, canInvite)
		if err != nil {
			return nil, err
		}
		rows, err := h.Store.ListInvites(ctx, store.ListInvitesParams{HouseholdID: p.User.HouseholdID, GroupID: p.User.GroupID})
		if err != nil {
			return nil, h.fail(ctx, "list invites", err)
		}
		out := &invitesOutput{Body: []InviteOut{}}
		for _, r := range rows {
			out.Body = append(out.Body, InviteOut{ID: r.ID, UsesLeft: int(r.UsesLeft), Email: r.Email, ExpiresAt: r.ExpiresAt, CreatedAt: r.CreatedAt})
		}
		return out, nil
	})

	type createInviteInput struct {
		Body struct {
			Uses  int    `json:"uses,omitempty" minimum:"1" maximum:"100" default:"1" doc:"How many accounts the invite can create"`
			Email string `json:"email,omitempty" maxLength:"254" doc:"Limit the invite to this address and email the link to it"`
		}
	}
	type createInviteOutput struct {
		Body struct {
			InviteOut
			Link    string `json:"link" doc:"The invite link. It is shown only once."`
			Emailed bool   `json:"emailed" doc:"True when the link was sent by email"`
		}
	}
	huma.Register(a, huma.Operation{
		OperationID: "create-invite", Method: http.MethodPost, Path: "/api/v1/households/self/invites",
		Summary: "Invite people to your household", Description: "Needs the invite permission.",
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusCreated,
		Errors: []int{http.StatusUnauthorized, http.StatusForbidden},
	}, func(ctx context.Context, in *createInviteInput) (*createInviteOutput, error) {
		p, err := signedInWith(ctx, canInvite)
		if err != nil {
			return nil, err
		}
		uses := in.Body.Uses
		if uses == 0 {
			uses = 1
		}
		if e := strings.TrimSpace(in.Body.Email); e != "" && !strings.Contains(e, "@") {
			return nil, huma.Error422UnprocessableEntity("Enter a valid email address.")
		}
		link, err := h.Auth.CreateInvite(ctx, p, uses, in.Body.Email)
		if err != nil {
			return nil, h.fail(ctx, "create invite", err)
		}
		r := link.Invite
		out := &createInviteOutput{}
		out.Body.InviteOut = InviteOut{ID: r.ID, UsesLeft: int(r.UsesLeft), Email: r.Email, ExpiresAt: r.ExpiresAt, CreatedAt: r.CreatedAt}
		out.Body.Link = link.Link
		out.Body.Emailed = link.Sent
		return out, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "delete-invite", Method: http.MethodDelete, Path: "/api/v1/households/self/invites/{id}",
		Summary: "Revoke an invite", Description: "Needs the invite permission.",
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusNoContent,
		Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound},
	}, func(ctx context.Context, in *idPath) (*struct{}, error) {
		p, err := signedInWith(ctx, canInvite)
		if err != nil {
			return nil, err
		}
		n, err := h.Store.DeleteInvite(ctx, store.DeleteInviteParams{ID: in.ID, HouseholdID: p.User.HouseholdID, GroupID: p.User.GroupID})
		if err != nil {
			return nil, h.fail(ctx, "delete invite", err)
		}
		if n == 0 {
			return nil, huma.Error404NotFound("Not found.")
		}
		return nil, nil
	})

	type householdsOutput struct {
		Body []HouseholdOut
	}
	huma.Register(a, huma.Operation{
		OperationID: "list-group-households", Method: http.MethodGet, Path: "/api/v1/groups/self/households",
		Summary: "Households in your group", Tags: []string{"Groups"}, Security: signedIn, Errors: []int{http.StatusUnauthorized},
	}, func(ctx context.Context, _ *struct{}) (*householdsOutput, error) {
		p, err := principal(ctx)
		if err != nil {
			return nil, err
		}
		rows, err := h.Store.ListHouseholds(ctx, p.User.GroupID)
		if err != nil {
			return nil, h.fail(ctx, "list households", err)
		}
		out := &householdsOutput{Body: []HouseholdOut{}}
		for _, r := range rows {
			out.Body = append(out.Body, householdOut(r))
		}
		return out, nil
	})

	type createHouseholdInput struct {
		Body struct {
			Name string `json:"name" minLength:"1" maxLength:"64"`
		}
	}
	huma.Register(a, huma.Operation{
		OperationID: "create-household", Method: http.MethodPost, Path: "/api/v1/groups/self/households",
		Summary: "Add a household to your group", Description: "Needs the manage group permission.",
		Tags: []string{"Groups"}, Security: signedIn, DefaultStatus: http.StatusCreated,
		Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusConflict},
	}, func(ctx context.Context, in *createHouseholdInput) (*householdOutput, error) {
		p, err := signedInWith(ctx, canManageGroup)
		if err != nil {
			return nil, err
		}
		name := strings.TrimSpace(in.Body.Name)
		hh, err := h.Store.CreateHousehold(ctx, store.CreateHouseholdParams{GroupID: p.User.GroupID, Name: name, Slug: slug.Make(name, "household")})
		if err != nil {
			return nil, h.fail(ctx, "create household", auth.MapUnique(err))
		}
		return &householdOutput{Body: householdOut(hh)}, nil
	})
}
