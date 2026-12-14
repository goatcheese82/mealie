package social

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// Comment is a comment of a person on a recipe.
type Comment struct {
	ID       uuid.UUID
	RecipeID uuid.UUID
	// UserID is nil when the account of the writer is deleted.
	UserID    *uuid.UUID
	UserName  string
	Body      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// CanEdit reports whether the actor can change the text: only the writer can.
func (c Comment) CanEdit(a recipes.Actor) bool { return c.UserID != nil && *c.UserID == a.UserID }

// CanDelete reports whether the actor can delete the comment: the writer
// and an admin can.
func (c Comment) CanDelete(a recipes.Actor) bool { return a.Admin || c.CanEdit(a) }

func commentOf(c store.GetRecipeCommentRow) Comment {
	return Comment{
		ID: c.ID, RecipeID: c.RecipeID, UserID: c.UserID, UserName: c.UserName,
		Body: c.Body, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}
}

// Comments gives the comments of a recipe, oldest first.
func (s *Service) Comments(ctx context.Context, a recipes.Actor, recipeID uuid.UUID) ([]Comment, error) {
	if err := s.recipe(ctx, a, recipeID); err != nil {
		return nil, err
	}
	rows, err := s.q.ListRecipeComments(ctx, store.ListRecipeCommentsParams{RecipeID: recipeID, GroupID: a.GroupID})
	if err != nil {
		return nil, err
	}
	out := make([]Comment, 0, len(rows))
	for _, r := range rows {
		out = append(out, commentOf(store.GetRecipeCommentRow(r)))
	}
	return out, nil
}

func (s *Service) comment(ctx context.Context, a recipes.Actor, id uuid.UUID) (Comment, error) {
	r, err := s.q.GetRecipeComment(ctx, store.GetRecipeCommentParams{ID: id, GroupID: a.GroupID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Comment{}, ErrNotFound
	}
	if err != nil {
		return Comment{}, err
	}
	return commentOf(r), nil
}

func commentText(body string) (string, error) {
	body, err := text(body, MaxComment)
	if err != nil {
		return "", err
	}
	if body == "" {
		return "", ErrNoText
	}
	return body, nil
}

// AddComment writes a comment of the actor on a recipe. A recipe with
// "disable comments" takes no new comments, and keeps the ones it has.
func (s *Service) AddComment(ctx context.Context, a recipes.Actor, recipeID uuid.UUID, body string) (Comment, error) {
	body, err := commentText(body)
	if err != nil {
		return Comment{}, err
	}
	r, err := s.find(ctx, a, recipeID)
	if err != nil {
		return Comment{}, err
	}
	if r.DisableComments {
		return Comment{}, ErrCommentsOff
	}
	n, err := s.q.CountRecipeComments(ctx, recipeID)
	if err != nil {
		return Comment{}, err
	}
	if n >= MaxComments {
		return Comment{}, ErrTooMany
	}
	id, err := s.q.CreateRecipeComment(ctx, store.CreateRecipeCommentParams{
		GroupID: a.GroupID, RecipeID: recipeID, UserID: &a.UserID, Body: body,
	})
	if err != nil {
		return Comment{}, gone(err)
	}
	return s.comment(ctx, a, id)
}

// EditComment changes the text of a comment of the actor.
func (s *Service) EditComment(ctx context.Context, a recipes.Actor, id uuid.UUID, body string) (Comment, error) {
	body, err := commentText(body)
	if err != nil {
		return Comment{}, err
	}
	c, err := s.comment(ctx, a, id)
	if err != nil {
		return Comment{}, err
	}
	if !c.CanEdit(a) {
		return Comment{}, ErrForbidden
	}
	n, err := s.q.UpdateRecipeComment(ctx, store.UpdateRecipeCommentParams{ID: id, Body: body})
	if err != nil {
		return Comment{}, err
	}
	if n == 0 {
		return Comment{}, ErrNotFound
	}
	return s.comment(ctx, a, id)
}

// RemoveComment deletes a comment. The writer and an admin can.
func (s *Service) RemoveComment(ctx context.Context, a recipes.Actor, id uuid.UUID) error {
	c, err := s.comment(ctx, a, id)
	if err != nil {
		return err
	}
	if !c.CanDelete(a) {
		return ErrForbidden
	}
	n, err := s.q.DeleteRecipeComment(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
