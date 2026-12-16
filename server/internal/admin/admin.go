// Package admin is the work of the instance admin: the people, groups and
// households of every group, the numbers of the instance, and the clean-up
// of the data folder.
package admin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/goatcheese82/mealie/server/internal/auth"
	"github.com/goatcheese82/mealie/server/internal/slug"
	"github.com/goatcheese82/mealie/server/internal/store"
)

var (
	// ErrNotFound means that the user, group or household does not exist.
	ErrNotFound = errors.New("admin: not found")
	// ErrOwnAccount means that an admin tried to delete their own account,
	// or to take away their own admin permission.
	ErrOwnAccount = errors.New("admin: not with your own account")
	// ErrHasPeople means that a group or household still has people.
	ErrHasPeople = errors.New("admin: the group or household has people")
	// ErrWrongHousehold means that the household is not in the group.
	ErrWrongHousehold = errors.New("admin: the household is not in the group")
	// ErrLastHousehold means that a group would have no household.
	ErrLastHousehold = errors.New("admin: the last household of a group")
)

// InvalidError means that a value is not good. Msg says which and why.
type InvalidError struct{ Msg string }

func (e *InvalidError) Error() string { return "admin: " + e.Msg }

// RecipeFiles removes the files of recipes. *media.Store is one.
type RecipeFiles interface {
	DeleteRecipe(recipeID uuid.UUID) error
}

// Service does the work of the instance admin.
type Service struct {
	pool    *pgxpool.Pool
	q       *store.Queries
	files   RecipeFiles
	dataDir string
	log     *slog.Logger
}

// New returns a Service. dataDir is the data folder of the server.
func New(pool *pgxpool.Pool, files RecipeFiles, dataDir string, log *slog.Logger) *Service {
	return &Service{pool: pool, q: store.New(pool), files: files, dataDir: dataDir, log: log}
}

// inTx runs fn in a transaction that holds the admin lock.
func (s *Service) inTx(ctx context.Context, fn func(q *store.Queries) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.LockAdmin(ctx); err != nil {
			return err
		}
		return fn(q)
	})
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

var username = regexp.MustCompile(`^[A-Za-z0-9._-]{2,64}$`)

// cleanName trims a name of a group or household and checks it.
func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 64 {
		return "", &InvalidError{Msg: "a name has 1 to 64 characters"}
	}
	return name, nil
}

// removeFiles removes the folders of recipes that a delete took away. A
// folder that stays is found by the clean-up of the maintenance page.
func (s *Service) removeFiles(ctx context.Context, ids []uuid.UUID) {
	for _, id := range ids {
		if err := s.files.DeleteRecipe(id); err != nil {
			s.log.WarnContext(ctx, "the files of a deleted recipe were not removed", "recipe", id, "error", err)
		}
	}
}

// UserInput is what an admin writes for a person.
type UserInput struct {
	GroupID     uuid.UUID
	HouseholdID uuid.UUID
	Email       string
	Username    string
	FullName    string
	Admin       bool
	// The permissions in the household and the group.
	ManageGroup     bool
	ManageHousehold bool
	Invite          bool
	Organize        bool
}

func (in *UserInput) clean() error {
	in.Email = strings.TrimSpace(in.Email)
	in.Username = strings.TrimSpace(in.Username)
	in.FullName = strings.TrimSpace(in.FullName)
	if a, err := mail.ParseAddress(in.Email); err != nil || a.Address != in.Email || len(in.Email) > 254 {
		return &InvalidError{Msg: "the email address is not valid"}
	}
	if !username.MatchString(in.Username) {
		return &InvalidError{Msg: "a username has 2 to 64 letters, digits, dots, hyphens or underscores"}
	}
	if len([]rune(in.FullName)) > 128 {
		return &InvalidError{Msg: "the full name is longer than 128 characters"}
	}
	return nil
}

// checkHousehold says whether the household is in the group.
func checkHousehold(ctx context.Context, q *store.Queries, groupID, householdID uuid.UUID) error {
	if _, err := q.GetHousehold(ctx, store.GetHouseholdParams{ID: householdID, GroupID: groupID}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrWrongHousehold
		}
		return err
	}
	return nil
}

// Users returns every person, by group, household and username.
func (s *Service) Users(ctx context.Context) ([]store.AdminListUsersRow, error) {
	return s.q.AdminListUsers(ctx)
}

// User returns a person.
func (s *Service) User(ctx context.Context, id uuid.UUID) (store.AdminGetUserRow, error) {
	u, err := s.q.AdminGetUser(ctx, id)
	return u, notFound(err)
}

// CreateUser makes an account with a password.
func (s *Service) CreateUser(ctx context.Context, in UserInput, password string) (store.AdminGetUserRow, error) {
	if err := in.clean(); err != nil {
		return store.AdminGetUserRow{}, err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return store.AdminGetUserRow{}, err
	}
	var id uuid.UUID
	err = s.inTx(ctx, func(q *store.Queries) error {
		if err := checkHousehold(ctx, q, in.GroupID, in.HouseholdID); err != nil {
			return err
		}
		id, err = q.AdminCreateUser(ctx, store.AdminCreateUserParams{
			GroupID: in.GroupID, HouseholdID: in.HouseholdID, Email: in.Email, Username: in.Username,
			FullName: in.FullName, PasswordHash: &hash, IsAdmin: in.Admin, CanManageGroup: in.ManageGroup,
			CanManageHousehold: in.ManageHousehold, CanInvite: in.Invite, CanOrganize: in.Organize,
		})
		return auth.MapUnique(err)
	})
	if err != nil {
		return store.AdminGetUserRow{}, err
	}
	return s.User(ctx, id)
}

// UpdateUser changes a person. self is the admin who changes it: an admin
// cannot take away their own admin permission.
func (s *Service) UpdateUser(ctx context.Context, self, id uuid.UUID, in UserInput) (store.AdminGetUserRow, error) {
	if err := in.clean(); err != nil {
		return store.AdminGetUserRow{}, err
	}
	if id == self && !in.Admin {
		return store.AdminGetUserRow{}, ErrOwnAccount
	}
	err := s.inTx(ctx, func(q *store.Queries) error {
		if _, err := q.GetUser(ctx, id); err != nil {
			return notFound(err)
		}
		if err := checkHousehold(ctx, q, in.GroupID, in.HouseholdID); err != nil {
			return err
		}
		return auth.MapUnique(q.AdminUpdateUser(ctx, store.AdminUpdateUserParams{
			ID: id, GroupID: in.GroupID, HouseholdID: in.HouseholdID, Email: in.Email, Username: in.Username,
			FullName: in.FullName, IsAdmin: in.Admin, CanManageGroup: in.ManageGroup,
			CanManageHousehold: in.ManageHousehold, CanInvite: in.Invite, CanOrganize: in.Organize,
		}))
	})
	if err != nil {
		return store.AdminGetUserRow{}, err
	}
	return s.User(ctx, id)
}

// DeleteUser deletes an account. Their recipes, meal plans and lists stay
// with the household. Their sessions, API tokens, favorites and ratings go.
func (s *Service) DeleteUser(ctx context.Context, self, id uuid.UUID) error {
	if id == self {
		return ErrOwnAccount
	}
	return s.inTx(ctx, func(q *store.Queries) error {
		n, err := q.AdminDeleteUser(ctx, id)
		if err == nil && n == 0 {
			return ErrNotFound
		}
		return err
	})
}

// Groups returns every group with its numbers, by name.
func (s *Service) Groups(ctx context.Context) ([]store.AdminListGroupsRow, error) {
	return s.q.AdminListGroups(ctx)
}

// Group returns a group with its numbers.
func (s *Service) Group(ctx context.Context, id uuid.UUID) (store.AdminGetGroupRow, error) {
	g, err := s.q.AdminGetGroup(ctx, id)
	return g, notFound(err)
}

// CreateGroup makes a group with its first household.
func (s *Service) CreateGroup(ctx context.Context, name, householdName string) (store.AdminGetGroupRow, error) {
	name, err := cleanName(name)
	if err != nil {
		return store.AdminGetGroupRow{}, err
	}
	if householdName, err = cleanName(householdName); err != nil {
		return store.AdminGetGroupRow{}, err
	}
	var id uuid.UUID
	err = s.inTx(ctx, func(q *store.Queries) error {
		g, err := q.CreateGroup(ctx, store.CreateGroupParams{Name: name, Slug: slug.Make(name, "group")})
		if err != nil {
			return auth.MapUnique(err)
		}
		id = g.ID
		_, err = q.CreateHousehold(ctx, store.CreateHouseholdParams{GroupID: g.ID, Name: householdName, Slug: slug.Make(householdName, "household")})
		return auth.MapUnique(err)
	})
	if err != nil {
		return store.AdminGetGroupRow{}, err
	}
	return s.Group(ctx, id)
}

// RenameGroup gives a group a new name. Its slug, which is in the
// addresses of its public pages, stays.
func (s *Service) RenameGroup(ctx context.Context, id uuid.UUID, name string) (store.AdminGetGroupRow, error) {
	name, err := cleanName(name)
	if err != nil {
		return store.AdminGetGroupRow{}, err
	}
	n, err := s.q.RenameGroup(ctx, store.RenameGroupParams{ID: id, Name: name})
	if err != nil {
		return store.AdminGetGroupRow{}, auth.MapUnique(err)
	}
	if n == 0 {
		return store.AdminGetGroupRow{}, ErrNotFound
	}
	return s.Group(ctx, id)
}

// DeleteGroup deletes a group without people, with all of its households
// and their recipes, plans, lists and files.
func (s *Service) DeleteGroup(ctx context.Context, id uuid.UUID) error {
	var recipes []uuid.UUID
	err := s.inTx(ctx, func(q *store.Queries) error {
		g, err := q.AdminGetGroup(ctx, id)
		if err != nil {
			return notFound(err)
		}
		if g.Users > 0 {
			return ErrHasPeople
		}
		if recipes, err = q.ListRecipeIDsOfGroup(ctx, id); err != nil {
			return err
		}
		_, err = q.DeleteGroup(ctx, id)
		return hasPeople(err)
	})
	if err != nil {
		return err
	}
	s.removeFiles(ctx, recipes)
	return nil
}

// hasPeople turns the error of a delete that people stopped into ErrHasPeople.
func hasPeople(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return ErrHasPeople
	}
	return err
}

// Households returns every household with its group and numbers.
func (s *Service) Households(ctx context.Context) ([]store.AdminListHouseholdsRow, error) {
	return s.q.AdminListHouseholds(ctx)
}

// Household returns a household with its group and numbers.
func (s *Service) Household(ctx context.Context, id uuid.UUID) (store.AdminGetHouseholdRow, error) {
	h, err := s.q.AdminGetHousehold(ctx, id)
	return h, notFound(err)
}

// HouseholdInput is what an admin writes for a household.
type HouseholdInput struct {
	Name            string
	Private         bool
	LockRecipeEdits bool
	FirstDayOfWeek  int
}

// CreateHousehold makes a household in a group.
func (s *Service) CreateHousehold(ctx context.Context, groupID uuid.UUID, name string) (store.AdminGetHouseholdRow, error) {
	name, err := cleanName(name)
	if err != nil {
		return store.AdminGetHouseholdRow{}, err
	}
	var id uuid.UUID
	err = s.inTx(ctx, func(q *store.Queries) error {
		if _, err := q.GetGroup(ctx, groupID); err != nil {
			return notFound(err)
		}
		h, err := q.CreateHousehold(ctx, store.CreateHouseholdParams{GroupID: groupID, Name: name, Slug: slug.Make(name, "household")})
		id = h.ID
		return auth.MapUnique(err)
	})
	if err != nil {
		return store.AdminGetHouseholdRow{}, err
	}
	return s.Household(ctx, id)
}

// UpdateHousehold changes the name and the settings of a household.
func (s *Service) UpdateHousehold(ctx context.Context, id uuid.UUID, in HouseholdInput) (store.AdminGetHouseholdRow, error) {
	name, err := cleanName(in.Name)
	if err != nil {
		return store.AdminGetHouseholdRow{}, err
	}
	if in.FirstDayOfWeek < 0 || in.FirstDayOfWeek > 6 {
		return store.AdminGetHouseholdRow{}, &InvalidError{Msg: "the first day of the week is 0 (Sunday) to 6"}
	}
	n, err := s.q.AdminUpdateHousehold(ctx, store.AdminUpdateHouseholdParams{
		ID: id, Name: name, Private: in.Private, LockRecipeEdits: in.LockRecipeEdits, FirstDayOfWeek: int16(in.FirstDayOfWeek),
	})
	if err != nil {
		return store.AdminGetHouseholdRow{}, auth.MapUnique(err)
	}
	if n == 0 {
		return store.AdminGetHouseholdRow{}, ErrNotFound
	}
	return s.Household(ctx, id)
}

// DeleteHousehold deletes a household without people, with its recipes,
// plans, lists and files. A group keeps at least one household.
func (s *Service) DeleteHousehold(ctx context.Context, id uuid.UUID) error {
	var recipes []uuid.UUID
	err := s.inTx(ctx, func(q *store.Queries) error {
		h, err := q.AdminGetHousehold(ctx, id)
		if err != nil {
			return notFound(err)
		}
		if h.Users > 0 {
			return ErrHasPeople
		}
		all, err := q.ListHouseholds(ctx, h.Household.GroupID)
		if err != nil {
			return err
		}
		if len(all) <= 1 {
			return ErrLastHousehold
		}
		if recipes, err = q.ListRecipeIDsOfHousehold(ctx, id); err != nil {
			return err
		}
		_, err = q.DeleteHousehold(ctx, id)
		return hasPeople(err)
	})
	if err != nil {
		return err
	}
	s.removeFiles(ctx, recipes)
	return nil
}

// Statistics returns the numbers of the instance.
func (s *Service) Statistics(ctx context.Context) (store.AdminStatisticsRow, error) {
	return s.q.AdminStatistics(ctx)
}

// Database returns the version and the size of the database.
func (s *Service) Database(ctx context.Context) (store.DatabaseInfoRow, error) {
	info, err := s.q.DatabaseInfo(ctx)
	if err != nil {
		return info, fmt.Errorf("admin: database info: %w", err)
	}
	return info, nil
}
