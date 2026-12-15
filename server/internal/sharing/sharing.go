// Package sharing has what people who are not signed in can read: the
// share links of recipes, and the public pages of a group.
package sharing

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/goatcheese82/mealie/server/internal/auth"
	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/store"
)

const (
	// DefaultDays is how long a share link works when the person does not say.
	DefaultDays = 30
	// MaxDays is the longest time that a share link can work.
	MaxDays = 365
	// MaxLinks is the most share links that one recipe can have at a time.
	MaxLinks = 20
)

var (
	// ErrNotFound means that the recipe, the link or the group is not
	// there, or that the person cannot read it.
	ErrNotFound = errors.New("sharing: not found")
	// ErrTooMany means that the recipe has MaxLinks links.
	ErrTooMany = errors.New("sharing: too many links")
	// ErrBadDays means that the number of days is not from 1 to MaxDays.
	ErrBadDays = errors.New("sharing: days out of range")
)

// Service reads and writes share links and reads the public data of a group.
type Service struct {
	pool    *pgxpool.Pool
	q       *store.Queries
	recipes *recipes.Service
}

// New returns a Service.
func New(pool *pgxpool.Pool, r *recipes.Service) *Service {
	return &Service{pool: pool, q: store.New(pool), recipes: r}
}

// Link is a share link of a recipe.
type Link struct {
	store.RecipeShareLink
	// UserName is the name of the person who made the link. It is empty
	// when the account is deleted.
	UserName string
}

func mapErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, recipes.ErrNotFound) {
		return ErrNotFound
	}
	return err
}

// Links returns the links of a recipe of the actor's group that have not
// ended, the oldest first.
func (s *Service) Links(ctx context.Context, a recipes.Actor, recipeID uuid.UUID) ([]Link, error) {
	if _, err := s.q.GetRecipe(ctx, store.GetRecipeParams{ID: recipeID, GroupID: a.GroupID}); err != nil {
		return nil, mapErr(err)
	}
	rows, err := s.q.ListRecipeShareLinks(ctx, store.ListRecipeShareLinksParams{RecipeID: recipeID, GroupID: a.GroupID})
	if err != nil {
		return nil, err
	}
	out := make([]Link, len(rows))
	for i, r := range rows {
		out[i] = Link{RecipeShareLink: r.RecipeShareLink, UserName: r.UserName}
	}
	return out, nil
}

// CreateLink makes a link for a recipe of the actor's group that works
// for the number of days. 0 days is DefaultDays.
func (s *Service) CreateLink(ctx context.Context, a recipes.Actor, recipeID uuid.UUID, days int, now time.Time) (Link, error) {
	if days == 0 {
		days = DefaultDays
	}
	if days < 1 || days > MaxDays {
		return Link{}, ErrBadDays
	}
	var out Link
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		// The lock makes the count right when two requests come together.
		if _, err := q.LockRecipeForUpdate(ctx, store.LockRecipeForUpdateParams{ID: recipeID, GroupID: a.GroupID}); err != nil {
			return mapErr(err)
		}
		n, err := q.CountRecipeShareLinks(ctx, recipeID)
		if err != nil {
			return err
		}
		if n >= MaxLinks {
			return ErrTooMany
		}
		row, err := q.CreateRecipeShareLink(ctx, store.CreateRecipeShareLinkParams{
			GroupID: a.GroupID, RecipeID: recipeID, Token: auth.NewToken(), UserID: &a.UserID,
			ExpiresAt: now.AddDate(0, 0, days),
		})
		out.RecipeShareLink = row
		return err
	})
	if err != nil {
		return Link{}, err
	}
	// The list has the name of the person. Read it from there.
	links, err := s.Links(ctx, a, recipeID)
	if err != nil {
		return Link{}, err
	}
	for _, l := range links {
		if l.ID == out.ID {
			return l, nil
		}
	}
	return out, nil
}

// DeleteLink deletes a link of the actor's group. The address of the link
// stops working.
func (s *Service) DeleteLink(ctx context.Context, a recipes.Actor, id uuid.UUID) error {
	n, err := s.q.DeleteRecipeShareLink(ctx, store.DeleteRecipeShareLinkParams{ID: id, GroupID: a.GroupID})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// Shared returns the link with the token, and the actor that reads its
// recipe. The error is ErrNotFound when no link has the token or the link
// has ended.
//
// The actor is of the group of the recipe and is no person: it can read
// the recipe, also when the recipe is not public. The caller gives it
// only to calls that read the recipe of the link.
func (s *Service) Shared(ctx context.Context, token string) (store.RecipeShareLink, recipes.Actor, error) {
	// A token is never this short, so do not ask the database.
	if len(token) < 32 || len(token) > 128 {
		return store.RecipeShareLink{}, recipes.Actor{}, ErrNotFound
	}
	link, err := s.q.GetRecipeShareLinkByToken(ctx, token)
	if err != nil {
		return store.RecipeShareLink{}, recipes.Actor{}, mapErr(err)
	}
	return link, recipes.Actor{GroupID: link.GroupID}, nil
}

// PurgeExpired deletes the links that have ended, and returns how many.
func (s *Service) PurgeExpired(ctx context.Context) (int64, error) {
	return s.q.DeleteExpiredRecipeShareLinks(ctx)
}

// Ref names a household, a tag, a category or a tool.
type Ref struct {
	ID   uuid.UUID
	Name string
	Slug string
}

// Cookbook is a public cookbook.
type Cookbook struct {
	store.Cookbook
	HouseholdName string
}

// Group is what a person who is not signed in can read about a group.
type Group struct {
	store.Group
	// Households are the households that are not private.
	Households []Ref
	// Cookbooks are the public cookbooks of those households.
	Cookbooks []Cookbook
	// Tags, Categories and Tools are the ones that a public recipe has.
	Tags, Categories, Tools []Ref
}

// Group returns the public data of the group with the slug. The error is
// ErrNotFound when no group has the slug, and when all households of the
// group are private: a visitor cannot tell the two apart.
func (s *Service) Group(ctx context.Context, slug string) (Group, error) {
	g, err := s.q.GetPublicGroup(ctx, slug)
	if err != nil {
		return Group{}, mapErr(err)
	}
	out := Group{Group: g, Households: []Ref{}, Cookbooks: []Cookbook{}, Tags: []Ref{}, Categories: []Ref{}, Tools: []Ref{}}
	households, err := s.q.ListPublicHouseholds(ctx, g.ID)
	if err != nil {
		return Group{}, err
	}
	for _, h := range households {
		out.Households = append(out.Households, Ref(h))
	}
	books, err := s.q.ListPublicCookbooks(ctx, g.ID)
	if err != nil {
		return Group{}, err
	}
	for _, b := range books {
		out.Cookbooks = append(out.Cookbooks, Cookbook{Cookbook: b.Cookbook, HouseholdName: b.HouseholdName})
	}
	tags, err := s.q.ListPublicTags(ctx, g.ID)
	if err != nil {
		return Group{}, err
	}
	for _, t := range tags {
		out.Tags = append(out.Tags, Ref(t))
	}
	categories, err := s.q.ListPublicCategories(ctx, g.ID)
	if err != nil {
		return Group{}, err
	}
	for _, t := range categories {
		out.Categories = append(out.Categories, Ref(t))
	}
	tools, err := s.q.ListPublicTools(ctx, g.ID)
	if err != nil {
		return Group{}, err
	}
	for _, t := range tools {
		out.Tools = append(out.Tools, Ref(t))
	}
	return out, nil
}

// PublicCookbook returns the public cookbook of the group with the id or
// the slug in ref.
func (g Group) PublicCookbook(ref string) (Cookbook, error) {
	for _, b := range g.Cookbooks {
		if b.Slug == ref || b.ID.String() == ref {
			return b, nil
		}
	}
	return Cookbook{}, ErrNotFound
}

// Food is a food that an ingredient line of a public recipe has.
type Food struct {
	ID         uuid.UUID
	Name       string
	PluralName string
}

// Foods returns the foods of the public recipes of the group, by name.
// Call it with the ID of a Group that Group returned.
func (s *Service) Foods(ctx context.Context, groupID uuid.UUID) ([]Food, error) {
	rows, err := s.q.ListPublicFoods(ctx, groupID)
	if err != nil {
		return nil, err
	}
	out := make([]Food, 0, len(rows))
	for _, r := range rows {
		out = append(out, Food(r))
	}
	return out, nil
}
