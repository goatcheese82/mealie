// Package social keeps what the people of a group say about their
// recipes: favourites and ratings, comments, and the timeline with the
// times a household made a recipe.
package social

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// Errors that the API maps to HTTP statuses.
var (
	// ErrNotFound means that the group has no such recipe, comment or
	// timeline entry.
	ErrNotFound = errors.New("social: not found")
	// ErrForbidden means that the thing is of another person or household.
	ErrForbidden = errors.New("social: not yours to change")
	// ErrBadRating means that a rating is not 0.5 to 5 in steps of a half.
	ErrBadRating = errors.New("social: a rating is from 0.5 to 5 in steps of a half")
	// ErrNoText means that a comment or a note has no text.
	ErrNoText = errors.New("social: the text is empty")
	// ErrTooLong means that a text is longer than its limit.
	ErrTooLong = errors.New("social: the text is too long")
	// ErrBadKind means that an entry is not 'made' or 'note'.
	ErrBadKind = errors.New("social: unknown kind of timeline entry")
	// ErrBadMeal means that the meal of an entry is not a meal of the planner.
	ErrBadMeal = errors.New("social: unknown meal")
	// ErrBadTime means that the time of an entry is too far away.
	ErrBadTime = errors.New("social: the time is not possible")
	// ErrBadCursor means that a cursor is not one that the timeline gave.
	ErrBadCursor = errors.New("social: bad cursor")
	// ErrCommentsOff means that the recipe takes no new comments.
	ErrCommentsOff = errors.New("social: comments are off for this recipe")
	// ErrTooMany means that a recipe has the most comments or entries it can have.
	ErrTooMany = errors.New("social: too many")
)

// Limits.
const (
	// MaxComment is the longest comment, in characters.
	MaxComment = 5000
	// MaxComments is the most comments of one recipe.
	MaxComments = 1000
	// MaxMessage is the longest text of a timeline entry, in characters.
	MaxMessage = 2000
	// MaxEvents is the most timeline entries of one household for one recipe.
	MaxEvents = 5000
)

// Service reads and writes marks, comments and the timeline.
type Service struct {
	pool *pgxpool.Pool
	q    *store.Queries
}

// New makes a service.
func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, q: store.New(pool)}
}

// recipe makes sure that the group of the actor has the recipe. Every
// person of a group can read all its recipes, so no more is necessary.
func (s *Service) recipe(ctx context.Context, a recipes.Actor, id uuid.UUID) error {
	_, err := s.find(ctx, a, id)
	return err
}

func (s *Service) find(ctx context.Context, a recipes.Actor, id uuid.UUID) (store.Recipe, error) {
	r, err := s.q.GetRecipe(ctx, store.GetRecipeParams{ID: id, GroupID: a.GroupID})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.Recipe{}, ErrNotFound
	}
	return r, err
}

// gone turns the error of a write for a recipe that was deleted a moment
// before into ErrNotFound.
func gone(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return ErrNotFound
	}
	return err
}

// text cleans a text that a person wrote, and checks its length.
func text(s string, limit int) (string, error) {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
	if utf8.RuneCountInString(s) > limit {
		return "", ErrTooLong
	}
	return s, nil
}

// Marks is what the group, the actor and the household of the actor
// think of a recipe.
type Marks struct {
	// Rating is the average of the ratings of the group. Nil when nobody
	// gave one.
	Rating      *float64
	RatingCount int
	// MyRating is the rating of the actor.
	MyRating *float64
	Favorite bool
	// LastMade is the last time the household of the actor made the recipe.
	LastMade  *time.Time
	TimesMade int
}

// Marks gives the marks of the recipes with these ids. A recipe that the
// group does not have is not in the answer.
func (s *Service) Marks(ctx context.Context, a recipes.Actor, ids []uuid.UUID) (map[uuid.UUID]Marks, error) {
	out := make(map[uuid.UUID]Marks, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.q.ListRecipeMarks(ctx, store.ListRecipeMarksParams{
		GroupID: a.GroupID, UserID: a.UserID, HouseholdID: a.HouseholdID, Ids: ids,
	})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		m := Marks{RatingCount: int(r.RatingCount), MyRating: r.MyRating, Favorite: r.Favorite, TimesMade: int(r.TimesMade)}
		if r.RatingCount > 0 {
			avg := math.Round(r.Rating*100) / 100
			m.Rating = &avg
		}
		if r.TimesMade > 0 {
			at := r.LastMade
			m.LastMade = &at
		}
		out[r.ID] = m
	}
	return out, nil
}

// marks gives the marks of one recipe.
func (s *Service) marks(ctx context.Context, a recipes.Actor, id uuid.UUID) (Marks, error) {
	all, err := s.Marks(ctx, a, []uuid.UUID{id})
	if err != nil {
		return Marks{}, err
	}
	m, ok := all[id]
	if !ok {
		return Marks{}, ErrNotFound
	}
	return m, nil
}

// ValidRating reports whether r is 0.5 to 5 in steps of a half.
func ValidRating(r float64) bool {
	return r >= 0.5 && r <= 5 && r*2 == math.Trunc(r*2)
}

// Rate sets the rating of the actor for a recipe. Nil takes it away.
func (s *Service) Rate(ctx context.Context, a recipes.Actor, recipeID uuid.UUID, rating *float64) (Marks, error) {
	if rating != nil && !ValidRating(*rating) {
		return Marks{}, ErrBadRating
	}
	if err := s.recipe(ctx, a, recipeID); err != nil {
		return Marks{}, err
	}
	err := s.q.SetRecipeRating(ctx, store.SetRecipeRatingParams{
		UserID: a.UserID, RecipeID: recipeID, GroupID: a.GroupID, Rating: rating,
	})
	if err != nil {
		return Marks{}, gone(err)
	}
	return s.marks(ctx, a, recipeID)
}

// SetFavorite makes a recipe a favourite of the actor, or not one.
func (s *Service) SetFavorite(ctx context.Context, a recipes.Actor, recipeID uuid.UUID, favorite bool) (Marks, error) {
	if err := s.recipe(ctx, a, recipeID); err != nil {
		return Marks{}, err
	}
	err := s.q.SetRecipeFavorite(ctx, store.SetRecipeFavoriteParams{
		UserID: a.UserID, RecipeID: recipeID, GroupID: a.GroupID, Favorite: favorite,
	})
	if err != nil {
		return Marks{}, gone(err)
	}
	return s.marks(ctx, a, recipeID)
}
