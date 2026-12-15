package api

import (
	"context"
	"errors"
	"net/http"
	"runtime"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/goatcheese82/mealie/server/internal/admin"
	"github.com/goatcheese82/mealie/server/internal/ai"
	"github.com/goatcheese82/mealie/server/internal/mail"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// InstanceInfo is the configuration of the server that the admin pages show.
type InstanceInfo struct {
	DataDir          string
	TimeZone         string
	AllowSignup      bool
	HTTPAllowHosts   []string
	NotifierServices []string
}

// NamedRef names a group or a household.
type NamedRef struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// AdminUserOut is a person as the instance admin sees them.
type AdminUserOut struct {
	MemberOut
	Group        NamedRef  `json:"group"`
	Household    NamedRef  `json:"household"`
	AuthMethod   string    `json:"authMethod" enum:"password,ldap,oidc,proxy"`
	FailedLogins int       `json:"failedLogins" doc:"Failed logins since the last good one"`
	CreatedAt    time.Time `json:"createdAt"`
}

func adminUserOut(u store.User, groupName, householdName string) AdminUserOut {
	return AdminUserOut{
		MemberOut: memberOut(u), AuthMethod: u.AuthMethod, FailedLogins: int(u.FailedLogins), CreatedAt: u.CreatedAt,
		Group:     NamedRef{ID: u.GroupID, Name: groupName},
		Household: NamedRef{ID: u.HouseholdID, Name: householdName},
	}
}

// AdminUserBody is what an admin writes for a person.
type AdminUserBody struct {
	GroupID     uuid.UUID   `json:"groupId"`
	HouseholdID uuid.UUID   `json:"householdId" doc:"A household of the group"`
	Email       string      `json:"email" format:"email" maxLength:"254"`
	Username    string      `json:"username" pattern:"^[A-Za-z0-9._-]{2,64}$" doc:"2 to 64 letters, digits, dots, hyphens or underscores"`
	FullName    string      `json:"fullName" maxLength:"128"`
	Permissions Permissions `json:"permissions"`
}

func (b AdminUserBody) input() admin.UserInput {
	return admin.UserInput{
		GroupID: b.GroupID, HouseholdID: b.HouseholdID, Email: b.Email, Username: b.Username, FullName: b.FullName,
		Admin: b.Permissions.Admin, ManageGroup: b.Permissions.ManageGroup, ManageHousehold: b.Permissions.ManageHousehold,
		Invite: b.Permissions.Invite, Organize: b.Permissions.Organize,
	}
}

// AdminNewUserBody is a new person with a password.
type AdminNewUserBody struct {
	AdminUserBody
	Password string `json:"password" minLength:"8" maxLength:"72"`
}

// AdminGroupOut is a group with its numbers.
type AdminGroupOut struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	Slug       string    `json:"slug" doc:"In the addresses of the public pages. It stays when the name changes."`
	Households int       `json:"households"`
	Users      int       `json:"users"`
	Recipes    int       `json:"recipes"`
	CreatedAt  time.Time `json:"createdAt"`
}

func adminGroupOut(g store.Group, households, users, recipes int64) AdminGroupOut {
	return AdminGroupOut{ID: g.ID, Name: g.Name, Slug: g.Slug, Households: int(households), Users: int(users), Recipes: int(recipes), CreatedAt: g.CreatedAt}
}

// AdminHouseholdOut is a household with its group and numbers.
type AdminHouseholdOut struct {
	HouseholdOut
	Group     NamedRef  `json:"group"`
	Users     int       `json:"users"`
	Recipes   int       `json:"recipes"`
	CreatedAt time.Time `json:"createdAt"`
}

func adminHouseholdOut(h store.Household, groupName string, users, recipes int64) AdminHouseholdOut {
	return AdminHouseholdOut{
		HouseholdOut: householdOut(h), Group: NamedRef{ID: h.GroupID, Name: groupName},
		Users: int(users), Recipes: int(recipes), CreatedAt: h.CreatedAt,
	}
}

// AdminHouseholdBody is what an admin writes for a household.
type AdminHouseholdBody struct {
	Name            string `json:"name" minLength:"1" maxLength:"64"`
	Private         bool   `json:"private"`
	LockRecipeEdits bool   `json:"lockRecipeEdits"`
	FirstDayOfWeek  int    `json:"firstDayOfWeek" minimum:"0" maximum:"6"`
}

// StatisticsOut are the numbers of the instance.
type StatisticsOut struct {
	Recipes         int `json:"recipes"`
	Users           int `json:"users"`
	Groups          int `json:"groups"`
	Households      int `json:"households"`
	Categories      int `json:"categories"`
	Tags            int `json:"tags"`
	Tools           int `json:"tools"`
	Foods           int `json:"foods"`
	Units           int `json:"units"`
	Cookbooks       int `json:"cookbooks"`
	MealPlanEntries int `json:"mealPlanEntries"`
	ShoppingLists   int `json:"shoppingLists"`
	Comments        int `json:"comments"`
}

// AIModelsOut names the model of each kind of work. Empty when it has none.
type AIModelsOut struct {
	Text  string `json:"text"`
	Image string `json:"image"`
	Audio string `json:"audio"`
}

// AboutOut is what the admin knows about the server.
type AboutOut struct {
	Version          string        `json:"version"`
	GoVersion        string        `json:"goVersion"`
	DatabaseVersion  string        `json:"databaseVersion"`
	DatabaseBytes    int64         `json:"databaseBytes"`
	BaseURL          string        `json:"baseUrl"`
	DataDir          string        `json:"dataDir"`
	TimeZone         string        `json:"timeZone"`
	AllowSignup      bool          `json:"allowSignup"`
	EmailEnabled     bool          `json:"emailEnabled"`
	HTTPAllowHosts   []string      `json:"httpAllowHosts" nullable:"false"`
	NotifierServices []string      `json:"notifierServices" nullable:"false" doc:"Empty when every service is allowed"`
	SignInMethods    []string      `json:"signInMethods" nullable:"false" enum:"password,ldap,oidc,proxy" doc:"The ways in which people can sign in"`
	OIDCProvider     string        `json:"oidcProvider" doc:"The name of the OpenID Connect provider. Empty when it is off."`
	AIModels         AIModelsOut   `json:"aiModels"`
	Statistics       StatisticsOut `json:"statistics"`
}

// StorageOut is what the data folder holds.
type StorageOut struct {
	DataBytes     int64 `json:"dataBytes"`
	RecipeBytes   int64 `json:"recipeBytes" doc:"Images and files of recipes"`
	ImportBytes   int64 `json:"importBytes" doc:"Uploaded files that wait for an import"`
	BackupBytes   int64 `json:"backupBytes" doc:"The backups"`
	OrphanFolders int   `json:"orphanFolders" doc:"Folders of recipes that are gone"`
	OrphanBytes   int64 `json:"orphanBytes"`
	StaleUploads  int   `json:"staleUploads" doc:"Uploads of images and backups, and restores, that did not finish"`
	StaleBytes    int64 `json:"staleBytes"`
}

// CleanedOut says what the clean-up removed.
type CleanedOut struct {
	OrphanFolders int   `json:"orphanFolders"`
	StaleUploads  int   `json:"staleUploads"`
	Bytes         int64 `json:"bytes"`
}

// AICheckOut says how a model answered.
type AICheckOut struct {
	Role    string `json:"role" enum:"text,image"`
	Model   string `json:"model"`
	OK      bool   `json:"ok"`
	Problem string `json:"problem" enum:",off,unreachable,status,rateLimited,badAnswer" doc:"Empty when ok"`
	Status  int    `json:"status" doc:"The HTTP status of the provider, for the problem status"`
}

func isAdmin(u store.User) bool { return u.IsAdmin }

func (h *handlers) oidcProvider() string {
	if h.OIDC == nil {
		return ""
	}
	return h.SignIn.OIDCName
}

func (h *handlers) signInMethods() []string {
	out := []string{"password"}
	if h.SignIn.LDAP {
		out = append(out, "ldap")
	}
	if h.OIDC != nil {
		out = append(out, "oidc")
	}
	if h.Proxy != nil {
		out = append(out, "proxy")
	}
	return out
}

// adminOnly returns the principal's user id when it is an instance admin.
func adminOnly(ctx context.Context) (uuid.UUID, error) {
	p, err := signedInWith(ctx, isAdmin)
	return p.User.ID, err
}

func (h *handlers) failAdmin(ctx context.Context, op string, err error) error {
	var bad *admin.InvalidError
	switch {
	case errors.As(err, &bad):
		return huma.Error422UnprocessableEntity(strings.ToUpper(bad.Msg[:1]) + bad.Msg[1:] + ".")
	case errors.Is(err, admin.ErrNotFound):
		return huma.Error404NotFound("Not found.")
	case errors.Is(err, admin.ErrOwnAccount):
		return huma.Error409Conflict("You cannot delete your own account or take away your own admin permission.")
	case errors.Is(err, admin.ErrHasPeople):
		return huma.Error409Conflict("Move or delete its people first.")
	case errors.Is(err, admin.ErrWrongHousehold):
		return huma.Error422UnprocessableEntity("The household is not in the group.")
	case errors.Is(err, admin.ErrLastHousehold):
		return huma.Error409Conflict("A group needs at least one household. Delete the group instead.")
	}
	return h.fail(ctx, op, err)
}

func (h *handlers) registerAdmin(a huma.API) {
	h.registerAdminUsers(a)
	h.registerAdminGroups(a)
	h.registerAdminHouseholds(a)
	h.registerAdminServer(a)
	h.registerAdminBackups(a)
}

func (h *handlers) registerAdminUsers(a huma.API) {
	tags := []string{"Admin"}
	const base = "/api/v1/admin/users"
	errs := []int{http.StatusUnauthorized, http.StatusForbidden}
	type usersOutput struct{ Body []AdminUserOut }
	type userOutput struct{ Body AdminUserOut }

	huma.Register(a, huma.Operation{
		OperationID: "admin-list-users", Method: http.MethodGet, Path: base,
		Summary: "All users", Description: "Every person of every group, by group, household and username.",
		Tags: tags, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, _ *struct{}) (*usersOutput, error) {
		if _, err := adminOnly(ctx); err != nil {
			return nil, err
		}
		users, err := h.Admin.Users(ctx)
		if err != nil {
			return nil, h.failAdmin(ctx, "admin list users", err)
		}
		out := &usersOutput{Body: make([]AdminUserOut, 0, len(users))}
		for _, u := range users {
			out.Body = append(out.Body, adminUserOut(u.User, u.GroupName, u.HouseholdName))
		}
		return out, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "admin-get-user", Method: http.MethodGet, Path: base + "/{id}",
		Summary: "A user", Tags: tags, Security: signedIn, Errors: append(errs, http.StatusNotFound),
	}, func(ctx context.Context, in *idPath) (*userOutput, error) {
		if _, err := adminOnly(ctx); err != nil {
			return nil, err
		}
		u, err := h.Admin.User(ctx, in.ID)
		if err != nil {
			return nil, h.failAdmin(ctx, "admin get user", err)
		}
		return &userOutput{Body: adminUserOut(u.User, u.GroupName, u.HouseholdName)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "admin-create-user", Method: http.MethodPost, Path: base,
		Summary: "Make a user", Description: "Makes an account with a password in a household of any group.",
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusCreated,
		Errors: append(errs, http.StatusConflict, http.StatusUnprocessableEntity),
	}, func(ctx context.Context, in *struct{ Body AdminNewUserBody }) (*userOutput, error) {
		if _, err := adminOnly(ctx); err != nil {
			return nil, err
		}
		u, err := h.Admin.CreateUser(ctx, in.Body.input(), in.Body.Password)
		if err != nil {
			return nil, h.failAdmin(ctx, "admin create user", err)
		}
		return &userOutput{Body: adminUserOut(u.User, u.GroupName, u.HouseholdName)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "admin-update-user", Method: http.MethodPut, Path: base + "/{id}",
		Summary: "Change a user", Description: "Changes the account, the permissions, and the group and household. An admin cannot take away their own admin permission.",
		Tags: tags, Security: signedIn,
		Errors: append(errs, http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity),
	}, func(ctx context.Context, in *struct {
		ID   uuid.UUID `path:"id"`
		Body AdminUserBody
	}) (*userOutput, error) {
		self, err := adminOnly(ctx)
		if err != nil {
			return nil, err
		}
		u, err := h.Admin.UpdateUser(ctx, self, in.ID, in.Body.input())
		if err != nil {
			return nil, h.failAdmin(ctx, "admin update user", err)
		}
		return &userOutput{Body: adminUserOut(u.User, u.GroupName, u.HouseholdName)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "admin-delete-user", Method: http.MethodDelete, Path: base + "/{id}",
		Summary: "Delete a user", Description: "Their recipes, meal plans and lists stay with the household. An admin cannot delete their own account.",
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusNoContent,
		Errors: append(errs, http.StatusNotFound, http.StatusConflict),
	}, func(ctx context.Context, in *idPath) (*struct{}, error) {
		self, err := adminOnly(ctx)
		if err != nil {
			return nil, err
		}
		if err := h.Admin.DeleteUser(ctx, self, in.ID); err != nil {
			return nil, h.failAdmin(ctx, "admin delete user", err)
		}
		return nil, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "admin-unlock-user", Method: http.MethodPost, Path: base + "/{id}/unlock",
		Summary: "Unlock a user", Description: "Clears failed logins and the lock.",
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusNoContent,
		Errors: append(errs, http.StatusNotFound),
	}, func(ctx context.Context, in *idPath) (*struct{}, error) {
		if _, err := adminOnly(ctx); err != nil {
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
		OperationID: "admin-create-reset-link", Method: http.MethodPost, Path: base + "/{id}/reset-link",
		Summary: "Make a password reset link", Description: "For instances without email. Give the link to the user.",
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusCreated,
		Errors: append(errs, http.StatusNotFound),
	}, func(ctx context.Context, in *idPath) (*resetLinkOutput, error) {
		if _, err := adminOnly(ctx); err != nil {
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

func (h *handlers) registerAdminGroups(a huma.API) {
	tags := []string{"Admin"}
	const base = "/api/v1/admin/groups"
	errs := []int{http.StatusUnauthorized, http.StatusForbidden}
	type groupsOutput struct{ Body []AdminGroupOut }
	type groupOutput struct{ Body AdminGroupOut }

	huma.Register(a, huma.Operation{
		OperationID: "admin-list-groups", Method: http.MethodGet, Path: base,
		Summary: "All groups", Tags: tags, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, _ *struct{}) (*groupsOutput, error) {
		if _, err := adminOnly(ctx); err != nil {
			return nil, err
		}
		groups, err := h.Admin.Groups(ctx)
		if err != nil {
			return nil, h.failAdmin(ctx, "admin list groups", err)
		}
		out := &groupsOutput{Body: make([]AdminGroupOut, 0, len(groups))}
		for _, g := range groups {
			out.Body = append(out.Body, adminGroupOut(g.Group, g.Households, g.Users, g.Recipes))
		}
		return out, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "admin-get-group", Method: http.MethodGet, Path: base + "/{id}",
		Summary: "A group", Tags: tags, Security: signedIn, Errors: append(errs, http.StatusNotFound),
	}, func(ctx context.Context, in *idPath) (*groupOutput, error) {
		if _, err := adminOnly(ctx); err != nil {
			return nil, err
		}
		g, err := h.Admin.Group(ctx, in.ID)
		if err != nil {
			return nil, h.failAdmin(ctx, "admin get group", err)
		}
		return &groupOutput{Body: adminGroupOut(g.Group, g.Households, g.Users, g.Recipes)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "admin-create-group", Method: http.MethodPost, Path: base,
		Summary: "Make a group", Description: "Makes a group with its first household.",
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusCreated,
		Errors: append(errs, http.StatusConflict, http.StatusUnprocessableEntity),
	}, func(ctx context.Context, in *struct {
		Body struct {
			Name          string `json:"name" minLength:"1" maxLength:"64"`
			HouseholdName string `json:"householdName" minLength:"1" maxLength:"64" doc:"The name of the first household"`
		}
	}) (*groupOutput, error) {
		if _, err := adminOnly(ctx); err != nil {
			return nil, err
		}
		g, err := h.Admin.CreateGroup(ctx, in.Body.Name, in.Body.HouseholdName)
		if err != nil {
			return nil, h.failAdmin(ctx, "admin create group", err)
		}
		return &groupOutput{Body: adminGroupOut(g.Group, g.Households, g.Users, g.Recipes)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "admin-update-group", Method: http.MethodPut, Path: base + "/{id}",
		Summary: "Rename a group", Description: "The slug stays, so the addresses of the public pages keep working.",
		Tags: tags, Security: signedIn, Errors: append(errs, http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity),
	}, func(ctx context.Context, in *struct {
		ID   uuid.UUID `path:"id"`
		Body struct {
			Name string `json:"name" minLength:"1" maxLength:"64"`
		}
	}) (*groupOutput, error) {
		if _, err := adminOnly(ctx); err != nil {
			return nil, err
		}
		g, err := h.Admin.RenameGroup(ctx, in.ID, in.Body.Name)
		if err != nil {
			return nil, h.failAdmin(ctx, "admin rename group", err)
		}
		return &groupOutput{Body: adminGroupOut(g.Group, g.Households, g.Users, g.Recipes)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "admin-delete-group", Method: http.MethodDelete, Path: base + "/{id}",
		Summary: "Delete a group", Description: "Only a group without people. Its households, recipes, plans, lists and files go with it.",
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusNoContent,
		Errors: append(errs, http.StatusNotFound, http.StatusConflict),
	}, func(ctx context.Context, in *idPath) (*struct{}, error) {
		if _, err := adminOnly(ctx); err != nil {
			return nil, err
		}
		if err := h.Admin.DeleteGroup(ctx, in.ID); err != nil {
			return nil, h.failAdmin(ctx, "admin delete group", err)
		}
		return nil, nil
	})
}

func (h *handlers) registerAdminHouseholds(a huma.API) {
	tags := []string{"Admin"}
	const base = "/api/v1/admin/households"
	errs := []int{http.StatusUnauthorized, http.StatusForbidden}
	type householdsOutput struct{ Body []AdminHouseholdOut }
	type householdOutput struct{ Body AdminHouseholdOut }

	huma.Register(a, huma.Operation{
		OperationID: "admin-list-households", Method: http.MethodGet, Path: base,
		Summary: "All households", Description: "The households of every group, by group and name.",
		Tags: tags, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, _ *struct{}) (*householdsOutput, error) {
		if _, err := adminOnly(ctx); err != nil {
			return nil, err
		}
		list, err := h.Admin.Households(ctx)
		if err != nil {
			return nil, h.failAdmin(ctx, "admin list households", err)
		}
		out := &householdsOutput{Body: make([]AdminHouseholdOut, 0, len(list))}
		for _, x := range list {
			out.Body = append(out.Body, adminHouseholdOut(x.Household, x.GroupName, x.Users, x.Recipes))
		}
		return out, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "admin-get-household", Method: http.MethodGet, Path: base + "/{id}",
		Summary: "A household", Tags: tags, Security: signedIn, Errors: append(errs, http.StatusNotFound),
	}, func(ctx context.Context, in *idPath) (*householdOutput, error) {
		if _, err := adminOnly(ctx); err != nil {
			return nil, err
		}
		x, err := h.Admin.Household(ctx, in.ID)
		if err != nil {
			return nil, h.failAdmin(ctx, "admin get household", err)
		}
		return &householdOutput{Body: adminHouseholdOut(x.Household, x.GroupName, x.Users, x.Recipes)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "admin-create-household", Method: http.MethodPost, Path: base,
		Summary: "Make a household", Description: "Makes a household in any group.",
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusCreated,
		Errors: append(errs, http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity),
	}, func(ctx context.Context, in *struct {
		Body struct {
			GroupID uuid.UUID `json:"groupId"`
			Name    string    `json:"name" minLength:"1" maxLength:"64"`
		}
	}) (*householdOutput, error) {
		if _, err := adminOnly(ctx); err != nil {
			return nil, err
		}
		x, err := h.Admin.CreateHousehold(ctx, in.Body.GroupID, in.Body.Name)
		if err != nil {
			return nil, h.failAdmin(ctx, "admin create household", err)
		}
		return &householdOutput{Body: adminHouseholdOut(x.Household, x.GroupName, x.Users, x.Recipes)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "admin-update-household", Method: http.MethodPut, Path: base + "/{id}",
		Summary: "Change a household", Tags: tags, Security: signedIn,
		Errors: append(errs, http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity),
	}, func(ctx context.Context, in *struct {
		ID   uuid.UUID `path:"id"`
		Body AdminHouseholdBody
	}) (*householdOutput, error) {
		if _, err := adminOnly(ctx); err != nil {
			return nil, err
		}
		x, err := h.Admin.UpdateHousehold(ctx, in.ID, admin.HouseholdInput{
			Name: in.Body.Name, Private: in.Body.Private, LockRecipeEdits: in.Body.LockRecipeEdits, FirstDayOfWeek: in.Body.FirstDayOfWeek,
		})
		if err != nil {
			return nil, h.failAdmin(ctx, "admin update household", err)
		}
		return &householdOutput{Body: adminHouseholdOut(x.Household, x.GroupName, x.Users, x.Recipes)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "admin-delete-household", Method: http.MethodDelete, Path: base + "/{id}",
		Summary: "Delete a household", Description: "Only a household without people, and not the last of its group. Its recipes, plans, lists and files go with it.",
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusNoContent,
		Errors: append(errs, http.StatusNotFound, http.StatusConflict),
	}, func(ctx context.Context, in *idPath) (*struct{}, error) {
		if _, err := adminOnly(ctx); err != nil {
			return nil, err
		}
		if err := h.Admin.DeleteHousehold(ctx, in.ID); err != nil {
			return nil, h.failAdmin(ctx, "admin delete household", err)
		}
		return nil, nil
	})
}

func (h *handlers) registerAdminServer(a huma.API) {
	tags := []string{"Admin"}
	errs := []int{http.StatusUnauthorized, http.StatusForbidden}

	type aboutOutput struct{ Body AboutOut }
	huma.Register(a, huma.Operation{
		OperationID: "admin-about", Method: http.MethodGet, Path: "/api/v1/admin/about",
		Summary: "About the server", Description: "The version, the configuration and the numbers of the instance.",
		Tags: tags, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, _ *struct{}) (*aboutOutput, error) {
		if _, err := adminOnly(ctx); err != nil {
			return nil, err
		}
		db, err := h.Admin.Database(ctx)
		if err != nil {
			return nil, h.fail(ctx, "admin about", err)
		}
		st, err := h.Admin.Statistics(ctx)
		if err != nil {
			return nil, h.fail(ctx, "admin statistics", err)
		}
		models := h.AI.Models()
		out := &aboutOutput{Body: AboutOut{
			Version: h.Version, GoVersion: runtime.Version(), DatabaseVersion: db.Version, DatabaseBytes: db.Size,
			BaseURL: h.BaseURL, DataDir: h.Instance.DataDir, TimeZone: h.Instance.TimeZone,
			AllowSignup: h.Instance.AllowSignup, EmailEnabled: h.EmailEnabled,
			HTTPAllowHosts: append([]string{}, h.Instance.HTTPAllowHosts...), NotifierServices: append([]string{}, h.Instance.NotifierServices...),
			SignInMethods: h.signInMethods(), OIDCProvider: h.oidcProvider(),
			AIModels: AIModelsOut{Text: models[ai.RoleText], Image: models[ai.RoleImage], Audio: models[ai.RoleAudio]},
			Statistics: StatisticsOut{
				Recipes: int(st.Recipes), Users: int(st.Users), Groups: int(st.Groups), Households: int(st.Households),
				Categories: int(st.Categories), Tags: int(st.Tags), Tools: int(st.Tools), Foods: int(st.Foods), Units: int(st.Units),
				Cookbooks: int(st.Cookbooks), MealPlanEntries: int(st.MealPlanEntries), ShoppingLists: int(st.ShoppingLists), Comments: int(st.Comments),
			},
		}}
		return out, nil
	})

	type emailOutput struct {
		Body struct {
			OK    bool   `json:"ok"`
			Error string `json:"error" doc:"The error of the mail server. Empty when ok."`
		}
	}
	huma.Register(a, huma.Operation{
		OperationID: "admin-test-email", Method: http.MethodPost, Path: "/api/v1/admin/email-test",
		Summary: "Send a test email", Description: "Sends a short email through the SMTP settings of the server.",
		Tags: tags, Security: signedIn, Errors: append(errs, http.StatusServiceUnavailable),
	}, func(ctx context.Context, in *struct {
		Body struct {
			Email string `json:"email" format:"email" maxLength:"254"`
		}
	}) (*emailOutput, error) {
		if _, err := adminOnly(ctx); err != nil {
			return nil, err
		}
		if !h.EmailEnabled || h.Mail == nil {
			return nil, huma.Error503ServiceUnavailable("Email is off. Set SMTP_HOST and the other SMTP settings of the server.")
		}
		out := &emailOutput{}
		err := h.Mail.Send(ctx, mail.Message{
			To: in.Body.Email, Subject: "Test email from Mealie",
			Body: "This is a test email from the admin page of your Mealie server. Email works.",
		})
		if err != nil {
			h.Log.WarnContext(ctx, "the test email was not sent", "error", err)
			out.Body.Error = err.Error()
		} else {
			out.Body.OK = true
		}
		return out, nil
	})

	type storageOutput struct{ Body StorageOut }
	huma.Register(a, huma.Operation{
		OperationID: "admin-storage", Method: http.MethodGet, Path: "/api/v1/admin/maintenance",
		Summary: "The data folder", Description: "Sizes, and what the clean-up would remove.",
		Tags: tags, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, _ *struct{}) (*storageOutput, error) {
		if _, err := adminOnly(ctx); err != nil {
			return nil, err
		}
		s, err := h.Admin.Storage(ctx)
		if err != nil {
			return nil, h.fail(ctx, "admin storage", err)
		}
		return &storageOutput{Body: StorageOut{
			DataBytes: s.DataBytes, RecipeBytes: s.RecipeBytes, ImportBytes: s.ImportBytes, BackupBytes: s.BackupBytes,
			OrphanFolders: s.OrphanFolders, OrphanBytes: s.OrphanBytes, StaleUploads: s.StaleUploads, StaleBytes: s.StaleBytes,
		}}, nil
	})

	type cleanOutput struct{ Body CleanedOut }
	huma.Register(a, huma.Operation{
		OperationID: "admin-clean", Method: http.MethodPost, Path: "/api/v1/admin/maintenance/clean",
		Summary: "Clean the data folder", Description: "Removes the folders of recipes that are gone and the image uploads that did not finish, when they are older than an hour.",
		Tags: tags, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, _ *struct{}) (*cleanOutput, error) {
		if _, err := adminOnly(ctx); err != nil {
			return nil, err
		}
		c, err := h.Admin.Clean(ctx)
		if err != nil {
			return nil, h.fail(ctx, "admin clean", err)
		}
		return &cleanOutput{Body: CleanedOut{OrphanFolders: c.OrphanFolders, StaleUploads: c.StaleUploads, Bytes: c.Bytes}}, nil
	})

	type checkOutput struct{ Body AICheckOut }
	huma.Register(a, huma.Operation{
		OperationID: "admin-check-ai", Method: http.MethodPost, Path: "/api/v1/admin/ai/check",
		Summary: "Check a model", Description: "Asks the model of the text or image work a short question.",
		Tags: tags, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, in *struct {
		Body struct {
			Role string `json:"role" enum:"text,image"`
		}
	}) (*checkOutput, error) {
		if _, err := adminOnly(ctx); err != nil {
			return nil, err
		}
		role := ai.Role(in.Body.Role)
		out := &checkOutput{Body: AICheckOut{Role: in.Body.Role, Model: h.AI.Models()[role]}}
		err := h.AI.Check(ctx, role)
		var failed *ai.ProviderError
		switch {
		case err == nil:
			out.Body.OK = true
		case errors.Is(err, ai.ErrOff):
			out.Body.Problem = "off"
		case errors.Is(err, ai.ErrRateLimited):
			out.Body.Problem = "rateLimited"
		case errors.As(err, &failed) && failed.Status != 0:
			out.Body.Problem, out.Body.Status = "status", failed.Status
		case errors.As(err, &failed):
			out.Body.Problem = "unreachable"
		case errors.Is(err, ai.ErrBadAnswer), errors.Is(err, ai.ErrRefused), errors.Is(err, ai.ErrCutOff):
			out.Body.Problem = "badAnswer"
		default:
			return nil, h.fail(ctx, "admin check ai", err)
		}
		if err != nil {
			h.Log.WarnContext(ctx, "the check of a model failed", "role", role, "error", err)
		}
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
