package api

import (
	"archive/zip"
	"context"
	"mime"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/recipes"
)

// RecipeSettingsChangeIn changes the settings that it names and keeps the others.
type RecipeSettingsChangeIn struct {
	Public          *bool `json:"public,omitempty"`
	ShowNutrition   *bool `json:"showNutrition,omitempty"`
	ShowAssets      *bool `json:"showAssets,omitempty"`
	LandscapeView   *bool `json:"landscapeView,omitempty"`
	DisableComments *bool `json:"disableComments,omitempty"`
	Locked          *bool `json:"locked,omitempty" doc:"Only the owner of a recipe and admins can lock and unlock it"`
}

// RecipeBulkUpdateIn is one change to many recipes.
type RecipeBulkUpdateIn struct {
	RecipeIDs   []uuid.UUID            `json:"recipeIds" minItems:"1" maxItems:"500"`
	TagIDs      []uuid.UUID            `json:"tagIds,omitempty" maxItems:"100" doc:"Tags to add. The recipes keep their other tags."`
	CategoryIDs []uuid.UUID            `json:"categoryIds,omitempty" maxItems:"100" doc:"Categories to add. The recipes keep their other categories."`
	Settings    RecipeSettingsChangeIn `json:"settings,omitempty"`
}

// RecipeBulkDeleteIn names the recipes to delete.
type RecipeBulkDeleteIn struct {
	RecipeIDs []uuid.UUID `json:"recipeIds" minItems:"1" maxItems:"500"`
}

// RecipeBulkOut says how many recipes a bulk change changed.
type RecipeBulkOut struct {
	Count int `json:"count"`
}

const bulkDoc = "All or nothing: when you cannot change one of the recipes, nothing changes and the answer is 403 with the names of those recipes. " +
	"An id that is not a recipe of your group gives 404."

func (h *handlers) registerRecipeBulk(a huma.API) {
	tags := []string{"Recipes"}
	errs := []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusUnprocessableEntity}
	type output struct{ Body RecipeBulkOut }

	type updateInput struct{ Body RecipeBulkUpdateIn }
	huma.Register(a, huma.Operation{
		OperationID: "bulk-update-recipes", Method: http.MethodPost, Path: "/api/v1/recipes/bulk/update",
		Summary:     "Change many recipes",
		Description: "Adds tags and categories to the recipes, and sets the settings that the body names. " + bulkDoc,
		Tags:        tags, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, in *updateInput) (*output, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		s := in.Body.Settings
		n, err := h.Recipes.BulkUpdate(ctx, who, in.Body.RecipeIDs, recipes.BulkChange{
			TagIDs: in.Body.TagIDs, CategoryIDs: in.Body.CategoryIDs,
			Settings: recipes.SettingsChange{
				Public: s.Public, ShowNutrition: s.ShowNutrition, ShowAssets: s.ShowAssets,
				LandscapeView: s.LandscapeView, DisableComments: s.DisableComments, Locked: s.Locked,
			},
		})
		if err != nil {
			return nil, h.fail(ctx, "bulk update recipes", err)
		}
		return &output{Body: RecipeBulkOut{Count: n}}, nil
	})

	type deleteInput struct{ Body RecipeBulkDeleteIn }
	huma.Register(a, huma.Operation{
		OperationID: "bulk-delete-recipes", Method: http.MethodPost, Path: "/api/v1/recipes/bulk/delete",
		Summary:     "Delete many recipes",
		Description: "Only the owner of a recipe and admins can delete it. " + bulkDoc,
		Tags:        tags, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, in *deleteInput) (*output, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		n, err := h.Recipes.BulkDelete(ctx, who, in.Body.RecipeIDs)
		if err != nil {
			return nil, h.fail(ctx, "bulk delete recipes", err)
		}
		return &output{Body: RecipeBulkOut{Count: n}}, nil
	})

	type exportInput struct {
		IDs []uuid.UUID `query:"ids,explode" required:"true" minItems:"1" maxItems:"100" doc:"The recipes. Repeat the parameter for each recipe."`
	}
	huma.Register(a, huma.Operation{
		OperationID: "bulk-export-recipes", Method: http.MethodGet, Path: "/api/v1/recipes/bulk/export",
		Summary: "Export many recipes as one file",
		Description: "A zip file with one file `{slug}.zip` for each recipe, the same file as GET /api/v1/recipes/{id}/export/recipe.zip gives. " +
			"Import each one with POST /api/v1/recipes/import/file. An id that is not a recipe of your group gives 404.",
		Tags: tags, Security: signedIn, Errors: []int{http.StatusUnauthorized, http.StatusNotFound, http.StatusUnprocessableEntity},
		Responses: binary("The recipes", "application/zip"),
	}, func(ctx context.Context, in *exportInput) (*huma.StreamResponse, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		ids := uniqueIDs(in.IDs)
		found, err := h.Recipes.Summaries(ctx, who, ids)
		if err != nil {
			return nil, h.fail(ctx, "bulk export recipes", err)
		}
		if len(found) != len(ids) {
			return nil, h.fail(ctx, "bulk export recipes", recipes.ErrNotFound)
		}
		return &huma.StreamResponse{Body: func(hctx huma.Context) {
			ctx := hctx.Context()
			name := "recipes-" + time.Now().Format("2006-01-02") + ".zip"
			hctx.SetHeader("Content-Type", "application/zip")
			hctx.SetHeader("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
			hctx.SetHeader("Cache-Control", "private, no-store")
			hctx.SetHeader("X-Content-Type-Options", "nosniff")
			zw := zip.NewWriter(hctx.BodyWriter())
			for _, id := range ids {
				if err := h.writeExport(ctx, zw, who, id); err != nil {
					if ctx.Err() == nil {
						// The status is sent, so the client gets a file that is cut off.
						h.Log.ErrorContext(ctx, "request failed", "op", "write bulk recipe export", "recipe", id, "error", err)
					}
					return
				}
			}
			if err := zw.Close(); err != nil && ctx.Err() == nil {
				h.Log.ErrorContext(ctx, "request failed", "op", "write bulk recipe export", "error", err)
			}
		}}, nil
	})
}

// writeExport adds the export file of one recipe to the archive. The file
// is a zip already, so it is stored as it is.
func (h *handlers) writeExport(ctx context.Context, zw *zip.Writer, who recipes.Actor, id uuid.UUID) error {
	e, err := h.RecipeFiles.Export(ctx, who, id, true)
	if err != nil {
		return err
	}
	defer e.Close()
	w, err := zw.CreateHeader(&zip.FileHeader{Name: e.Slug + ".zip", Method: zip.Store, Modified: time.Now()})
	if err != nil {
		return err
	}
	return e.WriteZip(w)
}

// uniqueIDs returns the ids in their order, each one time.
func uniqueIDs(ids []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]bool, len(ids))
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
