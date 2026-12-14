// Package cookbooks keeps the cookbooks of a household. A cookbook is a
// named filter for the recipes of the group.
package cookbooks

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/slug"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// Errors that the API maps to HTTP statuses.
var (
	ErrNotFound = errors.New("cookbooks: not found")
	// ErrNoName means that a cookbook has no name.
	ErrNoName = errors.New("cookbooks: a cookbook needs a name")
	// ErrBadOrder means that a new order names a cookbook two times.
	ErrBadOrder = errors.New("cookbooks: a cookbook is in the order two times")
	// ErrTooMany means that the household has the most cookbooks it can have.
	ErrTooMany = errors.New("cookbooks: too many cookbooks")
)

// Limits.
const (
	// Max is the most cookbooks of one household.
	Max            = 100
	MaxName        = 256
	MaxDescription = 2000
	// MaxFilter is the longest filter of a cookbook.
	MaxFilter = 2000
)

// Cookbook is a cookbook with the name of its household.
type Cookbook struct {
	store.Cookbook
	HouseholdName string
}

// CanEdit reports whether the actor can change the cookbook: the members
// of its household can.
func (c Cookbook) CanEdit(a recipes.Actor) bool { return c.HouseholdID == a.HouseholdID }

// Input is what a person writes for a cookbook.
type Input struct {
	Name        string
	Description string
	// Filter is an expression in the filter language of the recipe list.
	// Empty is all recipes.
	Filter string
	Public bool
}

func (in *Input) clean() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	in.Filter = strings.TrimSpace(in.Filter)
	if in.Name == "" {
		return ErrNoName
	}
	if in.Filter == "" {
		return nil
	}
	return recipes.CheckFilter(in.Filter)
}

// Service reads and writes cookbooks.
type Service struct {
	pool *pgxpool.Pool
	q    *store.Queries
}

// New returns a Service.
func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, q: store.New(pool)}
}

func mapErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func slugTaken(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "cookbooks_group_slug_key"
}

// List returns the cookbooks of the group. The cookbooks of the actor's
// household are first, in their order. Then the other households come by
// name.
func (s *Service) List(ctx context.Context, a recipes.Actor) ([]Cookbook, error) {
	rows, err := s.q.ListCookbooks(ctx, store.ListCookbooksParams{GroupID: a.GroupID, HouseholdID: a.HouseholdID})
	if err != nil {
		return nil, err
	}
	out := make([]Cookbook, len(rows))
	for i, r := range rows {
		out[i] = Cookbook{Cookbook: r.Cookbook, HouseholdName: r.HouseholdName}
	}
	return out, nil
}

// Get returns one cookbook of the group.
func (s *Service) Get(ctx context.Context, a recipes.Actor, id uuid.UUID) (Cookbook, error) {
	r, err := s.q.GetCookbook(ctx, store.GetCookbookParams{ID: id, GroupID: a.GroupID})
	return Cookbook{Cookbook: r.Cookbook, HouseholdName: r.HouseholdName}, mapErr(err)
}

// GetBySlug returns the cookbook of the group that has the slug.
func (s *Service) GetBySlug(ctx context.Context, a recipes.Actor, slug string) (Cookbook, error) {
	r, err := s.q.GetCookbookBySlug(ctx, store.GetCookbookBySlugParams{Slug: slug, GroupID: a.GroupID})
	return Cookbook{Cookbook: r.Cookbook, HouseholdName: r.HouseholdName}, mapErr(err)
}

// Find returns the cookbook with the id or the slug in ref.
func (s *Service) Find(ctx context.Context, a recipes.Actor, ref string) (Cookbook, error) {
	if id, err := uuid.Parse(ref); err == nil {
		return s.Get(ctx, a, id)
	}
	return s.GetBySlug(ctx, a, ref)
}

// freeSlug returns base, or base with the lowest number suffix that is not taken.
func freeSlug(base string, taken []string) string {
	if !slices.Contains(taken, base) {
		return base
	}
	for n := 1; ; n++ {
		if s := base + "-" + strconv.Itoa(n); !slices.Contains(taken, s) {
			return s
		}
	}
}

// withSlug runs fn in a transaction that is the only one that changes the
// cookbooks of the household, with a slug for name that is free in the
// group. The slugs are read after the lock, so two requests of one
// household do not get the same slug. It tries again when another
// household takes the slug first.
func (s *Service) withSlug(ctx context.Context, a recipes.Actor, exceptID uuid.UUID, name string, fn func(q *store.Queries, slug string) error) error {
	base := slug.Make(name, "cookbook")
	var err error
	for range 3 {
		err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			q := s.q.WithTx(tx)
			if err := q.LockCookbooks(ctx, a.HouseholdID); err != nil {
				return err
			}
			taken, err := q.ListCookbookSlugs(ctx, store.ListCookbookSlugsParams{GroupID: a.GroupID, ExceptID: exceptID, Slug: base})
			if err != nil {
				return err
			}
			return fn(q, freeSlug(base, taken))
		})
		if !slugTaken(err) {
			break
		}
	}
	return mapErr(err)
}

// Create adds a cookbook to the actor's household, after its other cookbooks.
func (s *Service) Create(ctx context.Context, a recipes.Actor, in Input) (Cookbook, error) {
	if err := in.clean(); err != nil {
		return Cookbook{}, err
	}
	var id uuid.UUID
	err := s.withSlug(ctx, a, uuid.Nil, in.Name, func(q *store.Queries, slug string) error {
		n, err := q.CountCookbooks(ctx, a.HouseholdID)
		if err != nil {
			return err
		}
		if n >= Max {
			return ErrTooMany
		}
		id, err = q.CreateCookbook(ctx, store.CreateCookbookParams{
			GroupID: a.GroupID, HouseholdID: a.HouseholdID, Name: in.Name, Slug: slug,
			Description: in.Description, IsPublic: in.Public, Filter: in.Filter,
		})
		return err
	})
	if err != nil {
		return Cookbook{}, err
	}
	return s.Get(ctx, a, id)
}

// Update changes a cookbook of the actor's household. The slug follows
// the name.
func (s *Service) Update(ctx context.Context, a recipes.Actor, id uuid.UUID, in Input) (Cookbook, error) {
	if err := in.clean(); err != nil {
		return Cookbook{}, err
	}
	old, err := s.Get(ctx, a, id)
	if err != nil {
		return Cookbook{}, err
	}
	if !old.CanEdit(a) {
		// The other households of the group can read the cookbook, so the
		// answer does not hide it.
		return Cookbook{}, ErrNotFound
	}
	err = s.withSlug(ctx, a, id, in.Name, func(q *store.Queries, free string) error {
		// A new name that gives the same slug keeps the slug, also when the slug has a number.
		if slug.Make(in.Name, "cookbook") == slug.Make(old.Name, "cookbook") {
			free = old.Slug
		}
		n, err := q.UpdateCookbook(ctx, store.UpdateCookbookParams{
			ID: id, HouseholdID: a.HouseholdID, Name: in.Name, Slug: free,
			Description: in.Description, IsPublic: in.Public, Filter: in.Filter,
		})
		if err == nil && n == 0 {
			return ErrNotFound
		}
		return err
	})
	if err != nil {
		return Cookbook{}, err
	}
	return s.Get(ctx, a, id)
}

// Delete removes a cookbook of the actor's household. The recipes stay.
func (s *Service) Delete(ctx context.Context, a recipes.Actor, id uuid.UUID) error {
	n, err := s.q.DeleteCookbook(ctx, store.DeleteCookbookParams{ID: id, HouseholdID: a.HouseholdID})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// reorder puts the cookbooks in ids first, in that order. The other
// cookbooks keep their order after them. ok is false when ids has an id
// that have does not have.
func reorder(have, ids []uuid.UUID) (out []uuid.UUID, ok bool) {
	out = make([]uuid.UUID, 0, len(have))
	for _, id := range ids {
		if !slices.Contains(have, id) {
			return nil, false
		}
		out = append(out, id)
	}
	for _, id := range have {
		if !slices.Contains(ids, id) {
			out = append(out, id)
		}
	}
	return out, true
}

// Order puts the cookbooks of the actor's household in a new order: the
// cookbooks in ids first, then the others as they were.
func (s *Service) Order(ctx context.Context, a recipes.Actor, ids []uuid.UUID) error {
	for i, id := range ids {
		if slices.Contains(ids[:i], id) {
			return ErrBadOrder
		}
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.LockCookbooks(ctx, a.HouseholdID); err != nil {
			return err
		}
		have, err := q.ListCookbookIDs(ctx, a.HouseholdID)
		if err != nil {
			return err
		}
		next, ok := reorder(have, ids)
		if !ok {
			return ErrNotFound
		}
		type row struct {
			ID       uuid.UUID `json:"id"`
			Position int       `json:"position"`
		}
		rows := make([]row, len(next))
		for i, id := range next {
			rows[i] = row{ID: id, Position: i}
		}
		data, err := json.Marshal(rows)
		if err != nil {
			return err
		}
		return q.PlaceCookbooks(ctx, store.PlaceCookbooksParams{HouseholdID: a.HouseholdID, Rows: data})
	})
}
