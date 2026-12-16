package api

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/store"
)

// Ref names a group or household.
type Ref struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Slug string    `json:"slug"`
}

// Permissions are what a user may do beyond reading their household.
type Permissions struct {
	Admin           bool `json:"admin" doc:"Instance admin"`
	ManageGroup     bool `json:"manageGroup" doc:"Create and edit households in the group"`
	ManageHousehold bool `json:"manageHousehold" doc:"Edit the household and its members' permissions"`
	Invite          bool `json:"invite" doc:"Invite people to the household"`
	Organize        bool `json:"organize" doc:"Edit tags, categories, tools, foods and units"`
}

// UserOut is the signed-in user.
type UserOut struct {
	ID          uuid.UUID   `json:"id"`
	Email       string      `json:"email"`
	Username    string      `json:"username"`
	FullName    string      `json:"fullName"`
	AuthMethod  string      `json:"authMethod" enum:"password,ldap,oidc,proxy"`
	Permissions Permissions `json:"permissions"`
	Group       Ref         `json:"group"`
	Household   Ref         `json:"household"`
	CreatedAt   time.Time   `json:"createdAt"`
	Image       *string     `json:"image,omitempty" doc:"The address of the picture of the user. It changes when the picture changes. A user without a picture has none." example:"/api/v1/users/018f…/image.webp?v=mb1x2k"`
}

// MemberOut is a household member as other members see them.
type MemberOut struct {
	ID          uuid.UUID   `json:"id"`
	Email       string      `json:"email"`
	Username    string      `json:"username"`
	FullName    string      `json:"fullName"`
	Permissions Permissions `json:"permissions"`
	Locked      bool        `json:"locked"`
}

// HouseholdOut is a household and its settings.
type HouseholdOut struct {
	ID              uuid.UUID `json:"id"`
	Name            string    `json:"name"`
	Slug            string    `json:"slug"`
	Private         bool      `json:"private" doc:"No public pages for the household's recipes. Other households in the group can always read them."`
	LockRecipeEdits bool      `json:"lockRecipeEdits" doc:"Members of other households cannot edit the household's recipes"`
	FirstDayOfWeek  int       `json:"firstDayOfWeek" minimum:"0" maximum:"6" doc:"0 is Sunday"`
}

func permissionsOf(u store.User) Permissions {
	return Permissions{
		Admin: u.IsAdmin, ManageGroup: u.CanManageGroup, ManageHousehold: u.CanManageHousehold,
		Invite: u.CanInvite, Organize: u.CanOrganize,
	}
}

func memberOut(u store.User) MemberOut {
	return MemberOut{ID: u.ID, Email: u.Email, Username: u.Username, FullName: u.FullName, Permissions: permissionsOf(u), Locked: u.LockedAt != nil}
}

func householdOut(h store.Household) HouseholdOut {
	return HouseholdOut{ID: h.ID, Name: h.Name, Slug: h.Slug, Private: h.Private, LockRecipeEdits: h.LockRecipeEdits, FirstDayOfWeek: int(h.FirstDayOfWeek)}
}

func (h *handlers) userOut(ctx context.Context, u store.User) (UserOut, error) {
	g, err := h.Store.GetGroup(ctx, u.GroupID)
	if err != nil {
		return UserOut{}, err
	}
	hh, err := h.Store.GetHousehold(ctx, store.GetHouseholdParams{ID: u.HouseholdID, GroupID: u.GroupID})
	if err != nil {
		return UserOut{}, err
	}
	version, err := h.Avatars.Version(ctx, u.ID)
	if err != nil {
		return UserOut{}, err
	}
	return UserOut{
		ID: u.ID, Email: u.Email, Username: u.Username, FullName: u.FullName, AuthMethod: u.AuthMethod,
		Permissions: permissionsOf(u),
		Group:       Ref{ID: g.ID, Name: g.Name, Slug: g.Slug},
		Household:   Ref{ID: hh.ID, Name: hh.Name, Slug: hh.Slug},
		CreatedAt:   u.CreatedAt,
		Image:       userImageAddress(u.ID, version),
	}, nil
}
