package mealieimport

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/goatcheese82/mealie/server/internal/media"
	"github.com/goatcheese82/mealie/server/internal/store"
)

var (
	// ErrNotEmpty says that the database has data already.
	ErrNotEmpty = errors.New("mealieimport: the database is not empty: the import needs a database without groups and users")
	// ErrNoImageTools says that the backup has images and the server
	// cannot convert them.
	ErrNoImageTools = errors.New("mealieimport: the backup has recipe images, and vipsthumbnail and vipsheader are not on the PATH")
)

// VersionError says that the backup is from a Mealie version that the
// import does not know.
type VersionError struct{ Got string }

func (e *VersionError) Error() string {
	got := e.Got
	if got == "" {
		got = "unknown"
	}
	return fmt.Sprintf("mealieimport: the backup has database version %s, and the import reads version %s (Mealie 3.33)", got, SupportedVersion)
}

// Options change what Run does.
type Options struct {
	// DryRun writes the rows, checks them, and takes them out again. It
	// copies no files.
	DryRun bool
	// AnyVersion accepts a backup of a database version that is not
	// SupportedVersion.
	AnyVersion bool
	// NoImages leaves out the recipe images. Attached files are copied.
	NoImages bool
	// Zone is the time zone of the people who use the server. It says
	// which days of the meal plan are over. Nil is UTC.
	Zone *time.Location
	// Progress, when not nil, gets a line of text now and then while the
	// files are copied.
	Progress func(string)
}

// Report says what an import did.
type Report struct {
	// Version is the database version of the backup.
	Version string
	DryRun  bool
	// Imported counts what was written, in the order of the import.
	Imported []Count
	// NotImported counts the rows of the kinds that this version does not read.
	NotImported []Count
	Warnings    []string
}

// batchRows is how many rows go to the database in one round trip.
const batchRows = 500

// batch is the result of a sqlc batch query.
type batch interface{ Exec(func(int, error)) }

// insert sends the rows in batches. The first error names its row.
func insert[P any](rows []P, send func([]P) batch, what string, label func(P) string) error {
	for start := 0; start < len(rows); start += batchRows {
		part := rows[start:min(start+batchRows, len(rows))]
		var first error
		send(part).Exec(func(i int, err error) {
			if err != nil && first == nil {
				first = fmt.Errorf("%s %q: %w", what, label(part[i]), err)
			}
		})
		if first != nil {
			return first
		}
	}
	return nil
}

// Run imports the backup into an empty database and copies the recipe
// files into the data folder. All rows are written in one transaction:
// an error leaves the database as it was. The files are copied after the
// rows. A file that cannot be copied gives a warning, not an error.
func Run(ctx context.Context, pool *pgxpool.Pool, files *media.Store, backup *Backup, opt Options) (*Report, error) {
	if !opt.AnyVersion && backup.Version() != SupportedVersion {
		return nil, &VersionError{Got: backup.Version()}
	}
	zone := opt.Zone
	if zone == nil {
		zone = time.UTC
	}
	plan := build(&backup.dump, backup, time.Now().In(zone))
	if opt.NoImages {
		if n := len(plan.Images); n > 0 {
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("%d recipe images were left out, as asked.", n))
		}
		plan.Images = nil
	}
	if len(plan.Images) > 0 && !files.CanConvertImages() {
		return nil, ErrNoImageTools
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if err := writeRows(ctx, tx, plan); err != nil {
		return nil, err
	}
	report := &Report{Version: backup.Version(), DryRun: opt.DryRun, NotImported: plan.NotImported}
	if opt.DryRun {
		report.Imported = counts(plan, len(plan.Images), len(plan.Assets))
		report.Warnings = plan.Warnings
		return report, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}

	images, assets, warnings, err := copyFiles(ctx, store.New(pool), files, backup, plan, opt.Progress)
	report.Imported = counts(plan, images, assets)
	report.Warnings = append(plan.Warnings, warnings...)
	if err != nil {
		return report, fmt.Errorf("the rows are in the database, and the copy of the files stopped: %w", err)
	}
	return report, nil
}

func writeRows(ctx context.Context, tx pgx.Tx, p *Plan) error {
	q := store.New(tx)
	empty, err := q.ImportTargetIsEmpty(ctx)
	if err != nil {
		return fmt.Errorf("look at the database: %w", err)
	}
	if !empty {
		return ErrNotEmpty
	}
	id := func(u [16]byte) string { return fmt.Sprintf("%x", u[:4]) }
	steps := []func() error{
		func() error {
			return insert(p.Groups, func(r []store.ImportGroupParams) batch { return q.ImportGroup(ctx, r) },
				"group", func(r store.ImportGroupParams) string { return r.Name })
		},
		func() error {
			return insert(p.Households, func(r []store.ImportHouseholdParams) batch { return q.ImportHousehold(ctx, r) },
				"household", func(r store.ImportHouseholdParams) string { return r.Name })
		},
		func() error {
			return insert(p.Users, func(r []store.ImportUserParams) batch { return q.ImportUser(ctx, r) },
				"user", func(r store.ImportUserParams) string { return r.Email })
		},
		func() error {
			return insert(p.Labels, func(r []store.ImportLabelParams) batch { return q.ImportLabel(ctx, r) },
				"label", func(r store.ImportLabelParams) string { return r.Name })
		},
		func() error {
			return insert(p.Tags, func(r []store.ImportTagParams) batch { return q.ImportTag(ctx, r) },
				"tag", func(r store.ImportTagParams) string { return r.Name })
		},
		func() error {
			return insert(p.Categories, func(r []store.ImportCategoryParams) batch { return q.ImportCategory(ctx, r) },
				"category", func(r store.ImportCategoryParams) string { return r.Name })
		},
		func() error {
			return insert(p.Tools, func(r []store.ImportToolParams) batch { return q.ImportTool(ctx, r) },
				"tool", func(r store.ImportToolParams) string { return r.Name })
		},
		func() error {
			return insert(p.HouseholdTools, func(r []store.ImportHouseholdToolParams) batch { return q.ImportHouseholdTool(ctx, r) },
				"tool of a household", func(r store.ImportHouseholdToolParams) string { return id(r.ToolID) })
		},
		func() error {
			return insert(p.Units, func(r []store.ImportUnitParams) batch { return q.ImportUnit(ctx, r) },
				"unit", func(r store.ImportUnitParams) string { return r.Name })
		},
		func() error {
			return insert(p.Foods, func(r []store.ImportFoodParams) batch { return q.ImportFood(ctx, r) },
				"food", func(r store.ImportFoodParams) string { return r.Name })
		},
		func() error {
			return insert(p.HouseholdFoods, func(r []store.ImportHouseholdFoodParams) batch { return q.ImportHouseholdFood(ctx, r) },
				"food of a household", func(r store.ImportHouseholdFoodParams) string { return id(r.FoodID) })
		},
		func() error {
			return insert(p.FoodSubstitutions, func(r []store.ImportFoodSubstitutionParams) batch { return q.ImportFoodSubstitution(ctx, r) },
				"substitution of food", func(r store.ImportFoodSubstitutionParams) string { return id(r.FoodID) })
		},
		func() error {
			return insert(p.Recipes, func(r []store.ImportRecipeParams) batch { return q.ImportRecipe(ctx, r) },
				"recipe", func(r store.ImportRecipeParams) string { return r.Name })
		},
		func() error {
			return insert(p.Ingredients, func(r []store.ImportRecipeIngredientParams) batch { return q.ImportRecipeIngredient(ctx, r) },
				"ingredient line of recipe", func(r store.ImportRecipeIngredientParams) string { return id(r.RecipeID) })
		},
		func() error {
			return insert(p.IngredientSubstitutions, func(r []store.ImportRecipeIngredientSubstitutionParams) batch {
				return q.ImportRecipeIngredientSubstitution(ctx, r)
			}, "substitution of ingredient line", func(r store.ImportRecipeIngredientSubstitutionParams) string { return id(r.IngredientID) })
		},
		func() error {
			return insert(p.Instructions, func(r []store.ImportRecipeInstructionParams) batch { return q.ImportRecipeInstruction(ctx, r) },
				"step of recipe", func(r store.ImportRecipeInstructionParams) string { return id(r.RecipeID) })
		},
		func() error {
			return insert(p.InstructionIngredients, func(r []store.ImportRecipeInstructionIngredientParams) batch {
				return q.ImportRecipeInstructionIngredient(ctx, r)
			}, "ingredient of step", func(r store.ImportRecipeInstructionIngredientParams) string { return id(r.InstructionID) })
		},
		func() error {
			return insert(p.Notes, func(r []store.ImportRecipeNoteParams) batch { return q.ImportRecipeNote(ctx, r) },
				"note of recipe", func(r store.ImportRecipeNoteParams) string { return id(r.RecipeID) })
		},
		func() error {
			return insert(p.RecipeTags, func(r []store.ImportRecipeTagParams) batch { return q.ImportRecipeTag(ctx, r) },
				"tag of recipe", func(r store.ImportRecipeTagParams) string { return id(r.RecipeID) })
		},
		func() error {
			return insert(p.RecipeCategories, func(r []store.ImportRecipeCategoryParams) batch { return q.ImportRecipeCategory(ctx, r) },
				"category of recipe", func(r store.ImportRecipeCategoryParams) string { return id(r.RecipeID) })
		},
		func() error {
			return insert(p.RecipeTools, func(r []store.ImportRecipeToolParams) batch { return q.ImportRecipeTool(ctx, r) },
				"tool of recipe", func(r store.ImportRecipeToolParams) string { return id(r.RecipeID) })
		},
		func() error {
			return insert(p.Marks, func(r []store.ImportRecipeMarkParams) batch { return q.ImportRecipeMark(ctx, r) },
				"rating or favorite of recipe", func(r store.ImportRecipeMarkParams) string { return id(r.RecipeID) })
		},
		func() error {
			return insert(p.Comments, func(r []store.ImportRecipeCommentParams) batch { return q.ImportRecipeComment(ctx, r) },
				"comment on recipe", func(r store.ImportRecipeCommentParams) string { return id(r.RecipeID) })
		},
		func() error {
			return insert(p.ShareLinks, func(r []store.ImportRecipeShareLinkParams) batch { return q.ImportRecipeShareLink(ctx, r) },
				"share link of recipe", func(r store.ImportRecipeShareLinkParams) string { return id(r.RecipeID) })
		},
		func() error {
			return insert(p.Events, func(r []store.ImportRecipeEventParams) batch { return q.ImportRecipeEvent(ctx, r) },
				"timeline entry of recipe", func(r store.ImportRecipeEventParams) string { return id(r.RecipeID) })
		},
		func() error {
			return insert(p.Cookbooks, func(r []store.ImportCookbookParams) batch { return q.ImportCookbook(ctx, r) },
				"cookbook", func(r store.ImportCookbookParams) string { return r.Name })
		},
		func() error {
			return insert(p.MealPlanEntries, func(r []store.ImportMealPlanEntryParams) batch { return q.ImportMealPlanEntry(ctx, r) },
				"meal plan entry of", func(r store.ImportMealPlanEntryParams) string { return r.Day.Format(time.DateOnly) })
		},
		func() error {
			return insert(p.MealPlanRules, func(r []store.ImportMealPlanRuleParams) batch { return q.ImportMealPlanRule(ctx, r) },
				"meal plan rule", func(r store.ImportMealPlanRuleParams) string { return r.Filter })
		},
		func() error {
			return insert(p.ShoppingLists, func(r []store.ImportShoppingListParams) batch { return q.ImportShoppingList(ctx, r) },
				"shopping list", func(r store.ImportShoppingListParams) string { return r.Name })
		},
		func() error {
			return insert(p.ShoppingListItems, func(r []store.ImportShoppingListItemParams) batch { return q.ImportShoppingListItem(ctx, r) },
				"item of shopping list", func(r store.ImportShoppingListItemParams) string { return id(r.ListID) })
		},
		func() error {
			return insert(p.ShoppingListItemRecipes, func(r []store.ImportShoppingListItemRecipeParams) batch {
				return q.ImportShoppingListItemRecipe(ctx, r)
			}, "recipe of shopping list item", func(r store.ImportShoppingListItemRecipeParams) string { return id(r.ItemID) })
		},
		func() error {
			return insert(p.ShoppingListLabels, func(r []store.ImportShoppingListLabelParams) batch { return q.ImportShoppingListLabel(ctx, r) },
				"label of shopping list", func(r store.ImportShoppingListLabelParams) string { return id(r.ListID) })
		},
		func() error {
			return insert(p.RecipeActions, func(r []store.ImportRecipeActionParams) batch { return q.ImportRecipeAction(ctx, r) },
				"recipe action", func(r store.ImportRecipeActionParams) string { return r.Title })
		},
		func() error {
			return insert(p.Webhooks, func(r []store.ImportWebhookParams) batch { return q.ImportWebhook(ctx, r) },
				"webhook", func(r store.ImportWebhookParams) string { return r.Name })
		},
		func() error {
			return insert(p.Notifiers, func(r []store.ImportNotifierParams) batch { return q.ImportNotifier(ctx, r) },
				"notifier", func(r store.ImportNotifierParams) string { return r.Name })
		},
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return fmt.Errorf("write %w", err)
		}
	}
	return nil
}

func counts(p *Plan, images, assets int) []Count {
	return []Count{
		{"groups", len(p.Groups)}, {"households", len(p.Households)}, {"users", len(p.Users)},
		{"labels", len(p.Labels)}, {"tags", len(p.Tags)}, {"categories", len(p.Categories)}, {"tools", len(p.Tools)},
		{"units", len(p.Units)}, {"foods", len(p.Foods)},
		{"food substitutions", len(p.FoodSubstitutions) + len(p.IngredientSubstitutions)},
		{"recipes", len(p.Recipes)}, {"ingredient lines", len(p.Ingredients)}, {"steps", len(p.Instructions)},
		{"notes", len(p.Notes)}, {"recipe images", images}, {"attached files", assets},
		{"ratings and favorites", len(p.Marks)}, {"comments", len(p.Comments)}, {"share links", len(p.ShareLinks)}, {"timeline entries", len(p.Events)},
		{"cookbooks", len(p.Cookbooks)}, {"meal plan entries", len(p.MealPlanEntries)}, {"meal plan rules", len(p.MealPlanRules)},
		{"shopping lists", len(p.ShoppingLists)}, {"shopping list items", len(p.ShoppingListItems)},
		{"recipe actions", len(p.RecipeActions)}, {"webhooks", len(p.Webhooks)}, {"notifiers", len(p.Notifiers)},
	}
}

// copyWorkers is how many files are copied at the same time. The media
// store converts two images at a time.
const copyWorkers = 2

// copyFiles converts the recipe images and copies the attached files. It
// returns how many of each it stored, and a warning for each file that it
// could not store. The error is not nil only when ctx ends.
func copyFiles(ctx context.Context, q *store.Queries, files *media.Store, backup *Backup, p *Plan, progress func(string)) (images, assets int, warnings []string, err error) {
	var mu sync.Mutex
	done := 0
	total := len(p.Images) + len(p.Assets)
	finish := func(ok bool, count *int, warning string) {
		mu.Lock()
		defer mu.Unlock()
		if ok {
			*count++
		} else {
			warnings = append(warnings, warning)
		}
		done++
		if progress != nil && (done%25 == 0 || done == total) {
			progress(fmt.Sprintf("files: %d of %d", done, total))
		}
	}

	jobs := make(chan func())
	var wg sync.WaitGroup
	for range copyWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				job()
			}
		}()
	}
	send := func(job func()) bool {
		select {
		case jobs <- job:
			return true
		case <-ctx.Done():
			return false
		}
	}
	version := strconv.FormatInt(time.Now().UnixMilli(), 36)
	func() {
		for _, job := range p.Images {
			if !send(func() {
				err := copyImage(ctx, q, files, backup, job, version)
				finish(err == nil, &images, fmt.Sprintf("Recipe %q: the image could not be stored (%v). The recipe has no image.", job.RecipeName, err))
			}) {
				return
			}
		}
		for _, job := range p.Assets {
			if !send(func() {
				err := copyAsset(ctx, q, files, backup, job)
				finish(err == nil, &assets, fmt.Sprintf("Recipe %q: the file %q could not be stored (%v).", job.RecipeName, job.SourceName, err))
			}) {
				return
			}
		}
	}()
	close(jobs)
	wg.Wait()
	return images, assets, warnings, ctx.Err()
}

func copyImage(ctx context.Context, q *store.Queries, files *media.Store, backup *Backup, job ImageJob, version string) error {
	src, err := open(backup.images[job.RecipeID])
	if err != nil {
		return err
	}
	defer src.Close()
	if err := files.SaveImage(ctx, job.RecipeID, src); err != nil {
		return err
	}
	return q.ImportRecipeImageVersion(ctx, store.ImportRecipeImageVersionParams{ImageVersion: &version, ID: job.RecipeID})
}

func copyAsset(ctx context.Context, q *store.Queries, files *media.Store, backup *Backup, job AssetJob) error {
	src, err := open(backup.assets[job.RecipeID][job.SourceName])
	if err != nil {
		return err
	}
	defer src.Close()
	size, err := files.SaveAsset(job.RecipeID, job.ID, src)
	if err != nil {
		return err
	}
	if _, err := q.CreateRecipeAsset(ctx, store.CreateRecipeAssetParams{
		ID: job.ID, RecipeID: job.RecipeID, Name: job.Name, FileName: media.CleanFileName(job.SourceName), SizeBytes: size,
	}); err != nil {
		if rmErr := files.DeleteAsset(job.RecipeID, job.ID); rmErr != nil {
			return errors.Join(err, rmErr)
		}
		return err
	}
	return nil
}
