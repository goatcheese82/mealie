package recipes

import (
	"bytes"
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/store"
)

// MaxBulk is the most recipes that one bulk change can name.
const MaxBulk = 500

// SettingsChange changes the settings that are not nil, and keeps the others.
type SettingsChange struct {
	Public          *bool
	ShowNutrition   *bool
	ShowAssets      *bool
	LandscapeView   *bool
	DisableComments *bool
	Locked          *bool
}

func (c SettingsChange) empty() bool {
	return c.Public == nil && c.ShowNutrition == nil && c.ShowAssets == nil &&
		c.LandscapeView == nil && c.DisableComments == nil && c.Locked == nil
}

// BulkChange is one change to many recipes: tags and categories to add,
// and settings to set.
type BulkChange struct {
	TagIDs      []uuid.UUID
	CategoryIDs []uuid.UUID
	Settings    SettingsChange
}

// BlockedError names the recipes that the actor cannot change. A bulk
// change with such a recipe changes nothing. It is an ErrForbidden.
type BlockedError struct {
	Names []string
}

func (e *BlockedError) Error() string {
	return "recipes: not allowed for " + strconv.Itoa(len(e.Names)) + " recipes"
}

// Is makes errors.Is(err, ErrForbidden) true.
func (e *BlockedError) Is(target error) bool { return target == ErrForbidden }

// Text names the recipes for the user, at most five of them.
func (e *BlockedError) Text() string {
	const shown = 5
	if len(e.Names) <= shown {
		return strings.Join(e.Names, ", ")
	}
	return strings.Join(e.Names[:shown], ", ") + " and " + strconv.Itoa(len(e.Names)-shown) + " more"
}

// lockAll locks the recipes with the ids, in the actor's group. The error
// is ErrNotFound when one of them is not there.
func lockAll(ctx context.Context, q *store.Queries, a Actor, ids []uuid.UUID) ([]store.Recipe, error) {
	unique := slices.Clone(ids)
	slices.SortFunc(unique, func(x, y uuid.UUID) int { return bytes.Compare(x[:], y[:]) })
	unique = slices.Compact(unique)
	if len(unique) == 0 {
		return nil, invalid("Choose one or more recipes.")
	}
	if len(unique) > MaxBulk {
		return nil, invalid("Choose at most %d recipes at a time.", MaxBulk)
	}
	rows, err := q.LockRecipesForUpdate(ctx, store.LockRecipesForUpdateParams{GroupID: a.GroupID, Ids: unique})
	if err != nil {
		return nil, err
	}
	if len(rows) != len(unique) {
		return nil, ErrNotFound
	}
	return rows, nil
}

// BulkUpdate makes one change to many recipes of the actor's group, all or
// nothing. The actor must be able to edit each recipe, and to own each
// recipe whose lock the change turns on or off. It returns how many
// recipes changed.
func (s *Service) BulkUpdate(ctx context.Context, a Actor, ids []uuid.UUID, c BulkChange) (int, error) {
	if a.Visitor {
		return 0, ErrForbidden
	}
	if len(c.TagIDs) == 0 && len(c.CategoryIDs) == 0 && c.Settings.empty() {
		return 0, invalid("Choose what to change.")
	}
	if len(c.TagIDs) > 100 || len(c.CategoryIDs) > 100 {
		return 0, invalid("Choose at most 100 tags and 100 categories at a time.")
	}
	var changed []store.Recipe
	err := mapErr(s.inTx(ctx, func(q *store.Queries) error {
		rows, err := lockAll(ctx, q, a, ids)
		if err != nil {
			return err
		}
		blocked := &BlockedError{}
		recipeIDs := make([]uuid.UUID, 0, len(rows))
		for _, r := range rows {
			ok, err := canEdit(ctx, q, a, r)
			if err != nil {
				return err
			}
			// Only the owner and admins can lock and unlock.
			if lock := c.Settings.Locked; ok && lock != nil && *lock != r.Locked && !a.owns(r) {
				ok = false
			}
			if !ok {
				blocked.Names = append(blocked.Names, r.Name)
			}
			recipeIDs = append(recipeIDs, r.ID)
		}
		if len(blocked.Names) > 0 {
			slices.Sort(blocked.Names)
			return blocked
		}
		if len(c.TagIDs) > 0 {
			if err := q.AddTagsToRecipes(ctx, store.AddTagsToRecipesParams{GroupID: a.GroupID, RecipeIds: recipeIDs, TagIds: c.TagIDs}); err != nil {
				return err
			}
		}
		if len(c.CategoryIDs) > 0 {
			if err := q.AddCategoriesToRecipes(ctx, store.AddCategoriesToRecipesParams{GroupID: a.GroupID, RecipeIds: recipeIDs, CategoryIds: c.CategoryIDs}); err != nil {
				return err
			}
		}
		set := c.Settings
		for _, r := range rows {
			// This also marks the recipe as changed when only its tags or
			// categories change.
			r, err := q.SetRecipeSettings(ctx, store.SetRecipeSettingsParams{
				ID: r.ID, GroupID: a.GroupID, IsPublic: set.Public, ShowNutrition: set.ShowNutrition, ShowAssets: set.ShowAssets,
				LandscapeView: set.LandscapeView, DisableComments: set.DisableComments, Locked: set.Locked,
			})
			if err != nil {
				return err
			}
			changed = append(changed, r)
		}
		return nil
	}))
	if err != nil {
		return 0, err
	}
	for _, r := range changed {
		s.tell(ctx, Updated, a, r)
	}
	return len(changed), nil
}

// BulkDelete deletes many recipes of the actor's group, all or nothing.
// The actor must own each recipe, or be an admin. It returns how many
// recipes it deleted.
func (s *Service) BulkDelete(ctx context.Context, a Actor, ids []uuid.UUID) (int, error) {
	if a.Visitor {
		return 0, ErrForbidden
	}
	var gone []store.Recipe
	err := mapErr(s.inTx(ctx, func(q *store.Queries) error {
		rows, err := lockAll(ctx, q, a, ids)
		if err != nil {
			return err
		}
		blocked := &BlockedError{}
		for _, r := range rows {
			if !a.owns(r) {
				blocked.Names = append(blocked.Names, r.Name)
			}
		}
		if len(blocked.Names) > 0 {
			slices.Sort(blocked.Names)
			return blocked
		}
		for _, r := range rows {
			if _, err := q.DeleteRecipe(ctx, store.DeleteRecipeParams{ID: r.ID, GroupID: a.GroupID}); err != nil {
				return err
			}
		}
		gone = rows
		return nil
	}))
	if err != nil {
		return 0, err
	}
	for _, r := range gone {
		s.tell(ctx, Deleted, a, r)
		// The recipe is gone. Files that stay only use disk space.
		if err := s.media.DeleteRecipe(r.ID); err != nil {
			s.log.ErrorContext(ctx, "delete recipe files", "recipe", r.ID, "error", err)
		}
	}
	return len(gone), nil
}
