// Package recipes stores recipes and decides who can change them.
//
// Every member of a group can read all of the group's recipes. The owner
// and admins can always edit and delete a recipe. Other members can edit a
// recipe that is not locked, unless they are in a different household and
// the recipe's household does not allow edits from other households.
package recipes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/goatcheese82/mealie/server/internal/catalog"
	"github.com/goatcheese82/mealie/server/internal/media"
	"github.com/goatcheese82/mealie/server/internal/slug"
	"github.com/goatcheese82/mealie/server/internal/store"
)

var (
	// ErrNotFound means the recipe does not exist in the caller's group.
	ErrNotFound = errors.New("recipes: not found")
	// ErrForbidden means the caller may read the recipe but not change it.
	ErrForbidden = errors.New("recipes: not allowed")
	// ErrBadReference means the input names a unit, food, recipe, tag,
	// category or tool that is not in the group.
	ErrBadReference = errors.New("recipes: referenced item does not exist")
	// ErrBadCursor means the page cursor is not one this server made for this list.
	ErrBadCursor = errors.New("recipes: invalid cursor")
)

// InvalidError says what is wrong with the input, in words for the user.
type InvalidError struct{ Msg string }

func (e *InvalidError) Error() string { return "recipes: " + e.Msg }

func invalid(format string, args ...any) error {
	return &InvalidError{Msg: fmt.Sprintf(format, args...)}
}

// Actor is the signed-in user who makes a request.
type Actor struct {
	UserID      uuid.UUID
	GroupID     uuid.UUID
	HouseholdID uuid.UUID
	Admin       bool
	// Visitor is true for a person who is not signed in. A visitor has no
	// user and no household, and reads only the public recipes: see
	// publicRecipe. GroupID is the group of the page that the visitor
	// reads.
	Visitor bool
}

// Visitor is a person who is not signed in and reads the public pages of
// a group.
func Visitor(groupID uuid.UUID) Actor { return Actor{GroupID: groupID, Visitor: true} }

// publicRecipe is the SQL condition for a recipe r that a visitor can
// read: the recipe is public, and its household is not private.
const publicRecipe = "(r.is_public AND NOT EXISTS (SELECT 1 FROM households ph WHERE ph.id = r.household_id AND ph.private))"

func (a Actor) owns(r store.Recipe) bool {
	if a.Visitor {
		return false
	}
	return a.Admin || (r.UserID != nil && *r.UserID == a.UserID)
}

// find returns the recipe with the id that the actor can read: a recipe
// of the actor's group, and for a visitor a public recipe.
func (s *Service) find(ctx context.Context, a Actor, id uuid.UUID) (store.Recipe, error) {
	if !a.Visitor {
		r, err := s.q.GetRecipe(ctx, store.GetRecipeParams{ID: id, GroupID: a.GroupID})
		return r, mapErr(err)
	}
	r, err := s.q.GetPublicRecipe(ctx, id)
	if err == nil && a.GroupID != uuid.Nil && r.GroupID != a.GroupID {
		return store.Recipe{}, ErrNotFound
	}
	return r, mapErr(err)
}

// Service reads and writes recipes.
type Service struct {
	pool  *pgxpool.Pool
	q     *store.Queries
	media *media.Store
	log   *slog.Logger
	// changed hears of each new, changed and deleted recipe. Nil hears
	// nothing. It is set while workers can already use the service.
	changed atomic.Pointer[func(ctx context.Context, c Change)]
}

// ChangeKind says what happened to a recipe.
type ChangeKind string

// The kinds of changes.
const (
	Created ChangeKind = "created"
	Updated ChangeKind = "updated"
	Deleted ChangeKind = "deleted"
)

// Change is a new, changed or deleted recipe, for the listener of OnChange.
type Change struct {
	Kind ChangeKind
	// Actor is the person who made the change.
	Actor Actor
	// Recipe is the recipe after the change. For Deleted it is the recipe
	// as it was.
	Recipe store.Recipe
}

// OnChange sets the function that hears of each recipe that a person
// makes, changes or deletes, after the change is saved. It runs in the
// request and must not take long.
func (s *Service) OnChange(fn func(ctx context.Context, c Change)) { s.changed.Store(&fn) }

func (s *Service) tell(ctx context.Context, kind ChangeKind, a Actor, r store.Recipe) {
	if fn := s.changed.Load(); fn != nil {
		(*fn)(ctx, Change{Kind: kind, Actor: a, Recipe: r})
	}
}

// NewService returns a Service. files keeps the images and assets.
func NewService(pool *pgxpool.Pool, files *media.Store, log *slog.Logger) *Service {
	return &Service{pool: pool, q: store.New(pool), media: files, log: log}
}

// Ref names a tag, category, tool or recipe.
type Ref struct {
	ID   uuid.UUID
	Name string
	Slug string
}

// Summary is a recipe as lists show it.
type Summary struct {
	store.Recipe
	Tags       []Ref
	Categories []Ref
	Tools      []Ref
}

// Unit is the part of a unit that an ingredient line needs.
type Unit struct {
	ID                 uuid.UUID
	Name               string
	PluralName         string
	Abbreviation       string
	PluralAbbreviation string
	UseAbbreviation    bool
	Fraction           bool
}

// Food is the part of a food that an ingredient line needs.
type Food struct {
	ID         uuid.UUID
	Name       string
	PluralName string
	LabelID    *uuid.UUID
	// Substitutions are the ones the food has in every recipe.
	Substitutions []catalog.Substitution
}

// Ingredient is one line of a recipe's ingredient list.
type Ingredient struct {
	ID           uuid.UUID
	Title        string
	Quantity     *float64
	Unit         *Unit
	Food         *Food
	Note         string
	OriginalText string
	// Recipe is another recipe used as this ingredient.
	Recipe *Ref
	// Substitutions are the ones that hold in this recipe only.
	Substitutions []catalog.Substitution
}

// Instruction is one step of a recipe.
type Instruction struct {
	ID              uuid.UUID
	Title           string
	Summary         string
	Text            string
	DurationSeconds *int32
	// IngredientIDs are the ingredients the step uses, in list order.
	IngredientIDs []uuid.UUID
}

// Note is a note below a recipe.
type Note struct {
	ID    uuid.UUID
	Title string
	Text  string
}

// Recipe is a recipe with everything on it.
type Recipe struct {
	Summary
	Ingredients  []Ingredient
	Instructions []Instruction
	Notes        []Note
	Assets       []store.RecipeAsset
	// CanEdit and CanDelete say what the actor who asked can do.
	CanEdit   bool
	CanDelete bool
}

// Settings are the switches on a recipe.
type Settings struct {
	Public          bool
	ShowNutrition   bool
	ShowAssets      bool
	LandscapeView   bool
	DisableComments bool
	Locked          bool
}

// DefaultSettings are the settings of a new recipe.
var DefaultSettings = Settings{Public: true}

// IngredientInput is an ingredient line to save.
type IngredientInput struct {
	// ID keeps the id of a saved ingredient. An id that is not in the
	// recipe only connects the line to InstructionInput.IngredientIDs:
	// the saved ingredient gets a new id.
	ID                 *uuid.UUID
	Title              string
	Quantity           *float64
	UnitID             *uuid.UUID
	FoodID             *uuid.UUID
	Note               string
	OriginalText       string
	ReferencedRecipeID *uuid.UUID
	// Substitutions replaces the substitutions of the line.
	Substitutions []catalog.SubstitutionInput
}

// InstructionInput is a step to save.
type InstructionInput struct {
	// ID keeps the id of a saved step.
	ID              *uuid.UUID
	Title           string
	Summary         string
	Text            string
	DurationSeconds *int32
	IngredientIDs   []uuid.UUID
}

// NoteInput is a note to save.
type NoteInput struct {
	Title string
	Text  string
}

// Input is the full content of a recipe. Create and Update store exactly
// this: a list that is empty here is empty on the saved recipe.
type Input struct {
	Name        string
	Description string
	// The times as text. When a Seconds field is nil, the text is parsed.
	PrepTime       string
	PerformTime    string
	TotalTime      string
	PrepSeconds    *int32
	PerformSeconds *int32
	TotalSeconds   *int32
	Servings       float64
	YieldQuantity  float64
	YieldText      string
	SourceURL      string
	// Nutrition maps a nutrient to its amount as text. Empty amounts are dropped.
	Nutrition map[string]string
	// Extras is free-form data for integrations.
	Extras map[string]any
	// Settings is nil to use the defaults (Create) or keep the saved settings (Update).
	Settings     *Settings
	Ingredients  []IngredientInput
	Instructions []InstructionInput
	Notes        []NoteInput
	TagIDs       []uuid.UUID
	CategoryIDs  []uuid.UUID
	ToolIDs      []uuid.UUID
}

func (s *Service) inTx(ctx context.Context, fn func(q *store.Queries) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return fn(s.q.WithTx(tx)) })
}

// slugTaken reports whether err is the unique violation of a recipe slug.
func slugTaken(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "recipes_group_slug_key"
}

func mapErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return ErrBadReference
	}
	return err
}

// Get returns a recipe of the actor's group by id.
func (s *Service) Get(ctx context.Context, a Actor, id uuid.UUID) (Recipe, error) {
	r, err := s.find(ctx, a, id)
	if err != nil {
		return Recipe{}, err
	}
	return s.load(ctx, s.q, a, r)
}

// GetBySlug returns a recipe of the actor's group by slug.
func (s *Service) GetBySlug(ctx context.Context, a Actor, slug string) (Recipe, error) {
	var (
		r   store.Recipe
		err error
	)
	if a.Visitor {
		r, err = s.q.GetPublicRecipeBySlug(ctx, store.GetPublicRecipeBySlugParams{Slug: slug, GroupID: a.GroupID})
	} else {
		r, err = s.q.GetRecipeBySlug(ctx, store.GetRecipeBySlugParams{Slug: slug, GroupID: a.GroupID})
	}
	if err != nil {
		return Recipe{}, mapErr(err)
	}
	return s.load(ctx, s.q, a, r)
}

// Create saves a new recipe that the actor owns, in the actor's household.
func (s *Service) Create(ctx context.Context, a Actor, in Input) (Recipe, error) {
	if err := in.clean(); err != nil {
		return Recipe{}, err
	}
	settings := DefaultSettings
	if in.Settings != nil {
		settings = *in.Settings
	}
	nutrition, extras, err := in.documents()
	if err != nil {
		return Recipe{}, err
	}
	var out Recipe
	err = s.withSlug(ctx, a.GroupID, uuid.Nil, in.Name, func(q *store.Queries, slug string) error {
		r, err := q.CreateRecipe(ctx, store.CreateRecipeParams{
			GroupID: a.GroupID, HouseholdID: a.HouseholdID, UserID: &a.UserID,
			Name: in.Name, Slug: slug, Description: in.Description,
			PrepTime: in.PrepTime, PerformTime: in.PerformTime, TotalTime: in.TotalTime,
			PrepSeconds: in.PrepSeconds, PerformSeconds: in.PerformSeconds, TotalSeconds: in.TotalSeconds,
			Servings: in.Servings, YieldQuantity: in.YieldQuantity, YieldText: in.YieldText,
			SourceUrl: in.SourceURL, Nutrition: nutrition, Extras: extras,
			IsPublic: settings.Public, ShowNutrition: settings.ShowNutrition, ShowAssets: settings.ShowAssets,
			LandscapeView: settings.LandscapeView, DisableComments: settings.DisableComments, Locked: settings.Locked,
		})
		if err != nil {
			return err
		}
		if err := s.replaceParts(ctx, q, r, in); err != nil {
			return err
		}
		out, err = s.load(ctx, q, a, r)
		return err
	})
	if err == nil {
		s.tell(ctx, Created, a, out.Recipe)
	}
	return out, err
}

// Update replaces the content of a recipe.
func (s *Service) Update(ctx context.Context, a Actor, id uuid.UUID, in Input) (Recipe, error) {
	if err := in.clean(); err != nil {
		return Recipe{}, err
	}
	nutrition, extras, err := in.documents()
	if err != nil {
		return Recipe{}, err
	}
	var out Recipe
	err = s.withSlug(ctx, a.GroupID, id, in.Name, func(q *store.Queries, newSlug string) error {
		old, err := q.LockRecipeForUpdate(ctx, store.LockRecipeForUpdateParams{ID: id, GroupID: a.GroupID})
		if err != nil {
			return err
		}
		if ok, err := canEdit(ctx, q, a, old); err != nil {
			return err
		} else if !ok {
			return ErrForbidden
		}
		settings := settingsOf(old)
		if in.Settings != nil {
			settings = *in.Settings
		}
		// Only the owner and admins can lock and unlock.
		if settings.Locked != old.Locked && !a.owns(old) {
			return ErrForbidden
		}
		// The slug follows the name. It stays when the name's slug does not change.
		if slug.Make(in.Name, "recipe") == slug.Make(old.Name, "recipe") {
			newSlug = old.Slug
		}
		if err := checkReferences(ctx, q, id, in.Ingredients); err != nil {
			return err
		}
		r, err := q.UpdateRecipe(ctx, store.UpdateRecipeParams{
			ID: id, GroupID: a.GroupID, Name: in.Name, Slug: newSlug, Description: in.Description,
			PrepTime: in.PrepTime, PerformTime: in.PerformTime, TotalTime: in.TotalTime,
			PrepSeconds: in.PrepSeconds, PerformSeconds: in.PerformSeconds, TotalSeconds: in.TotalSeconds,
			Servings: in.Servings, YieldQuantity: in.YieldQuantity, YieldText: in.YieldText,
			SourceUrl: in.SourceURL, Nutrition: nutrition, Extras: extras,
			IsPublic: settings.Public, ShowNutrition: settings.ShowNutrition, ShowAssets: settings.ShowAssets,
			LandscapeView: settings.LandscapeView, DisableComments: settings.DisableComments, Locked: settings.Locked,
		})
		if err != nil {
			return err
		}
		if err := s.replaceParts(ctx, q, r, in); err != nil {
			return err
		}
		out, err = s.load(ctx, q, a, r)
		return err
	})
	if err == nil {
		s.tell(ctx, Updated, a, out.Recipe)
	}
	return out, err
}

// Delete removes a recipe. Only the owner and admins can delete.
func (s *Service) Delete(ctx context.Context, a Actor, id uuid.UUID) error {
	var gone store.Recipe
	err := mapErr(s.inTx(ctx, func(q *store.Queries) error {
		r, err := q.LockRecipeForUpdate(ctx, store.LockRecipeForUpdateParams{ID: id, GroupID: a.GroupID})
		if err != nil {
			return err
		}
		if !a.owns(r) {
			return ErrForbidden
		}
		gone = r
		_, err = q.DeleteRecipe(ctx, store.DeleteRecipeParams{ID: id, GroupID: a.GroupID})
		return err
	}))
	if err != nil {
		return err
	}
	s.tell(ctx, Deleted, a, gone)
	// The recipe is gone. Files that stay only use disk space.
	if err := s.media.DeleteRecipe(id); err != nil {
		s.log.ErrorContext(ctx, "delete recipe files", "recipe", id, "error", err)
	}
	return nil
}

func settingsOf(r store.Recipe) Settings {
	return Settings{
		Public: r.IsPublic, ShowNutrition: r.ShowNutrition, ShowAssets: r.ShowAssets,
		LandscapeView: r.LandscapeView, DisableComments: r.DisableComments, Locked: r.Locked,
	}
}

func canEdit(ctx context.Context, q *store.Queries, a Actor, r store.Recipe) (bool, error) {
	if a.Visitor {
		return false, nil
	}
	if a.owns(r) {
		return true, nil
	}
	if r.Locked {
		return false, nil
	}
	if r.HouseholdID == a.HouseholdID {
		return true, nil
	}
	locked, err := q.HouseholdLocksRecipeEdits(ctx, store.HouseholdLocksRecipeEditsParams{ID: r.HouseholdID, GroupID: r.GroupID})
	return !locked, err
}

// withSlug runs fn in a transaction with a slug for name that is free in
// the group. It tries again when another request takes the slug first.
func (s *Service) withSlug(ctx context.Context, groupID, exceptID uuid.UUID, name string, fn func(q *store.Queries, slug string) error) error {
	base := slug.Make(name, "recipe")
	var err error
	for range 3 {
		var taken []string
		taken, err = s.q.ListRecipeSlugs(ctx, store.ListRecipeSlugsParams{GroupID: groupID, ExceptID: exceptID, Slug: base})
		if err != nil {
			return err
		}
		free := freeSlug(base, taken)
		err = s.inTx(ctx, func(q *store.Queries) error { return fn(q, free) })
		if !slugTaken(err) {
			break
		}
	}
	return mapErr(err)
}

// freeSlug returns base, or base with the lowest number suffix that is not taken.
func freeSlug(base string, taken []string) string {
	used := make(map[string]bool, len(taken))
	for _, t := range taken {
		used[t] = true
	}
	if !used[base] {
		return base
	}
	for n := 1; ; n++ {
		if s := base + "-" + strconv.Itoa(n); !used[s] {
			return s
		}
	}
}

// clean trims the input and fills in what the server derives.
func (in *Input) clean() error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return invalid("A recipe needs a name.")
	}
	in.PrepTime, in.PerformTime, in.TotalTime = strings.TrimSpace(in.PrepTime), strings.TrimSpace(in.PerformTime), strings.TrimSpace(in.TotalTime)
	in.YieldText, in.SourceURL = strings.TrimSpace(in.YieldText), strings.TrimSpace(in.SourceURL)
	for _, t := range []struct {
		text    string
		seconds **int32
	}{{in.PrepTime, &in.PrepSeconds}, {in.PerformTime, &in.PerformSeconds}, {in.TotalTime, &in.TotalSeconds}} {
		if *t.seconds == nil {
			*t.seconds = ParseDuration(t.text)
		}
	}
	for i := range in.Ingredients {
		ing := &in.Ingredients[i]
		ing.Title, ing.Note, ing.OriginalText = strings.TrimSpace(ing.Title), strings.TrimSpace(ing.Note), strings.TrimSpace(ing.OriginalText)
	}
	return nil
}

// documents returns the JSON for the nutrition and extras columns.
func (in *Input) documents() (nutrition, extras []byte, err error) {
	n := map[string]string{}
	for k, v := range in.Nutrition {
		if v = strings.TrimSpace(v); v != "" {
			n[k] = v
		}
	}
	if nutrition, err = json.Marshal(n); err != nil {
		return nil, nil, err
	}
	if in.Extras == nil {
		in.Extras = map[string]any{}
	}
	extras, err = json.Marshal(in.Extras)
	return nutrition, extras, err
}

// checkReferences stops a recipe from using itself as an ingredient,
// directly or through other recipes.
func checkReferences(ctx context.Context, q *store.Queries, id uuid.UUID, ingredients []IngredientInput) error {
	var starts []uuid.UUID
	for _, ing := range ingredients {
		if ing.ReferencedRecipeID != nil {
			starts = append(starts, *ing.ReferencedRecipeID)
		}
	}
	if len(starts) == 0 {
		return nil
	}
	loops, err := q.RecipeReaches(ctx, store.RecipeReachesParams{Starts: starts, Target: id})
	if err != nil {
		return err
	}
	if loops {
		return invalid("A recipe cannot be an ingredient of itself, directly or through another recipe.")
	}
	return nil
}

// replaceParts stores the ingredients, steps, notes and organizers of in
// on the recipe, in place of what it had.
func (s *Service) replaceParts(ctx context.Context, q *store.Queries, r store.Recipe, in Input) error {
	oldIngredients, err := q.ListRecipeIngredientIDs(ctx, r.ID)
	if err != nil {
		return err
	}
	oldInstructions, err := q.ListRecipeInstructionIDs(ctx, r.ID)
	if err != nil {
		return err
	}
	// Deleting the steps and ingredients also deletes their links.
	if err := q.DeleteRecipeInstructions(ctx, r.ID); err != nil {
		return err
	}
	if err := q.DeleteRecipeIngredients(ctx, r.ID); err != nil {
		return err
	}
	if err := q.DeleteRecipeNotes(ctx, r.ID); err != nil {
		return err
	}

	type ingredientRow struct {
		ID                 uuid.UUID  `json:"id"`
		Position           int        `json:"position"`
		Title              string     `json:"title"`
		Quantity           *float64   `json:"quantity"`
		UnitID             *uuid.UUID `json:"unit_id"`
		FoodID             *uuid.UUID `json:"food_id"`
		Note               string     `json:"note"`
		OriginalText       string     `json:"original_text"`
		ReferencedRecipeID *uuid.UUID `json:"referenced_recipe_id"`
	}
	keep := keeper(oldIngredients)
	// sent maps the id the caller gave to the id the ingredient is saved with.
	sent := map[uuid.UUID]uuid.UUID{}
	ingredients := make([]ingredientRow, 0, len(in.Ingredients))
	substitutions := []map[string]any{}
	for i, ing := range in.Ingredients {
		id := keep(ing.ID)
		for _, sub := range ing.Substitutions {
			if sub.FoodID != nil && ing.FoodID != nil && *sub.FoodID == *ing.FoodID {
				return invalid("Ingredient %d names its own food as a substitute.", i+1)
			}
		}
		substitutions = append(substitutions, catalog.SubstitutionRows(ing.Substitutions, map[string]any{"ingredient_id": id})...)
		if ing.ID != nil {
			if _, dup := sent[*ing.ID]; !dup {
				sent[*ing.ID] = id
			}
		}
		ingredients = append(ingredients, ingredientRow{
			ID: id, Position: i, Title: ing.Title, Quantity: ing.Quantity, UnitID: ing.UnitID, FoodID: ing.FoodID,
			Note: ing.Note, OriginalText: ing.OriginalText, ReferencedRecipeID: ing.ReferencedRecipeID,
		})
	}

	type instructionRow struct {
		ID              uuid.UUID `json:"id"`
		Position        int       `json:"position"`
		Title           string    `json:"title"`
		Summary         string    `json:"summary"`
		Text            string    `json:"text"`
		DurationSeconds *int32    `json:"duration_seconds"`
	}
	type linkRow struct {
		InstructionID uuid.UUID `json:"instruction_id"`
		IngredientID  uuid.UUID `json:"ingredient_id"`
	}
	keep = keeper(oldInstructions)
	instructions := make([]instructionRow, 0, len(in.Instructions))
	links := []linkRow{}
	for i, step := range in.Instructions {
		id := keep(step.ID)
		instructions = append(instructions, instructionRow{
			ID: id, Position: i, Title: strings.TrimSpace(step.Title), Summary: strings.TrimSpace(step.Summary),
			Text: step.Text, DurationSeconds: step.DurationSeconds,
		})
		for _, ref := range step.IngredientIDs {
			ingredientID, ok := sent[ref]
			if !ok {
				return invalid("Step %d uses an ingredient that is not in the recipe.", i+1)
			}
			links = append(links, linkRow{InstructionID: id, IngredientID: ingredientID})
		}
	}

	type noteRow struct {
		Position int    `json:"position"`
		Title    string `json:"title"`
		Text     string `json:"text"`
	}
	notes := make([]noteRow, 0, len(in.Notes))
	for i, n := range in.Notes {
		notes = append(notes, noteRow{Position: i, Title: strings.TrimSpace(n.Title), Text: n.Text})
	}

	insert := func(rows any, n int, run func(raw []byte) error) error {
		if n == 0 {
			return nil
		}
		raw, err := json.Marshal(rows)
		if err != nil {
			return err
		}
		return run(raw)
	}
	if err := insert(ingredients, len(ingredients), func(raw []byte) error {
		return q.InsertRecipeIngredients(ctx, store.InsertRecipeIngredientsParams{RecipeID: r.ID, GroupID: r.GroupID, Rows: raw})
	}); err != nil {
		return err
	}
	if err := insert(substitutions, len(substitutions), func(raw []byte) error {
		return q.InsertRecipeIngredientSubstitutions(ctx, store.InsertRecipeIngredientSubstitutionsParams{GroupID: r.GroupID, Rows: raw})
	}); err != nil {
		return err
	}
	if err := insert(instructions, len(instructions), func(raw []byte) error {
		return q.InsertRecipeInstructions(ctx, store.InsertRecipeInstructionsParams{RecipeID: r.ID, Rows: raw})
	}); err != nil {
		return err
	}
	if err := insert(links, len(links), func(raw []byte) error { return q.InsertRecipeInstructionLinks(ctx, raw) }); err != nil {
		return err
	}
	if err := insert(notes, len(notes), func(raw []byte) error {
		return q.InsertRecipeNotes(ctx, store.InsertRecipeNotesParams{RecipeID: r.ID, Rows: raw})
	}); err != nil {
		return err
	}

	if err := q.DeleteRecipeTags(ctx, r.ID); err != nil {
		return err
	}
	if err := q.DeleteRecipeCategories(ctx, r.ID); err != nil {
		return err
	}
	if err := q.DeleteRecipeTools(ctx, r.ID); err != nil {
		return err
	}
	if len(in.TagIDs) > 0 {
		if err := q.InsertRecipeTags(ctx, store.InsertRecipeTagsParams{RecipeID: r.ID, GroupID: r.GroupID, Ids: in.TagIDs}); err != nil {
			return err
		}
	}
	if len(in.CategoryIDs) > 0 {
		if err := q.InsertRecipeCategories(ctx, store.InsertRecipeCategoriesParams{RecipeID: r.ID, GroupID: r.GroupID, Ids: in.CategoryIDs}); err != nil {
			return err
		}
	}
	if len(in.ToolIDs) > 0 {
		if err := q.InsertRecipeTools(ctx, store.InsertRecipeToolsParams{RecipeID: r.ID, GroupID: r.GroupID, Ids: in.ToolIDs}); err != nil {
			return err
		}
	}
	return nil
}

// keeper returns a function that gives a row its id: the id the caller
// sent when the recipe had a row with that id, and a new id otherwise.
// Each old id is kept one time.
func keeper(old []uuid.UUID) func(sent *uuid.UUID) uuid.UUID {
	free := make(map[uuid.UUID]bool, len(old))
	for _, id := range old {
		free[id] = true
	}
	return func(sent *uuid.UUID) uuid.UUID {
		if sent != nil && free[*sent] {
			free[*sent] = false
			return *sent
		}
		return uuid.Must(uuid.NewV7())
	}
}

// load reads everything on a recipe.
func (s *Service) load(ctx context.Context, q *store.Queries, a Actor, r store.Recipe) (Recipe, error) {
	summaries, err := summarize(ctx, q, []store.Recipe{r})
	if err != nil {
		return Recipe{}, err
	}
	out := Recipe{Summary: summaries[0], Ingredients: []Ingredient{}, Instructions: []Instruction{}, Notes: []Note{}}

	ingredients, err := q.ListRecipeIngredients(ctx, r.ID)
	if err != nil {
		return Recipe{}, err
	}
	lineSubs := map[uuid.UUID][]catalog.Substitution{}
	subRows, err := q.ListRecipeIngredientSubstitutions(ctx, r.ID)
	if err != nil {
		return Recipe{}, err
	}
	for _, row := range subRows {
		lineSubs[row.IngredientID] = append(lineSubs[row.IngredientID], catalog.Substitution{
			FoodID: row.SubstituteFoodID, FoodName: val(row.SubstituteName), FoodPluralName: val(row.SubstitutePluralName), Note: row.Note,
		})
	}
	var foodIDs []uuid.UUID
	for _, row := range ingredients {
		if row.FoodID != nil {
			foodIDs = append(foodIDs, *row.FoodID)
		}
	}
	foodSubs, err := catalog.FoodSubstitutions(ctx, q, foodIDs)
	if err != nil {
		return Recipe{}, err
	}
	for _, row := range ingredients {
		ing := Ingredient{
			ID: row.ID, Title: row.Title, Quantity: row.Quantity, Note: row.Note, OriginalText: row.OriginalText,
			Substitutions: lineSubs[row.ID],
		}
		if row.UnitID != nil && row.UnitName != nil {
			ing.Unit = &Unit{
				ID: *row.UnitID, Name: *row.UnitName, PluralName: val(row.UnitPluralName),
				Abbreviation: val(row.UnitAbbreviation), PluralAbbreviation: val(row.UnitPluralAbbreviation),
				UseAbbreviation: val(row.UnitUseAbbreviation), Fraction: val(row.UnitFraction),
			}
		}
		if row.FoodID != nil && row.FoodName != nil {
			ing.Food = &Food{
				ID: *row.FoodID, Name: *row.FoodName, PluralName: val(row.FoodPluralName), LabelID: row.FoodLabelID,
				Substitutions: foodSubs[*row.FoodID],
			}
		}
		if row.ReferencedRecipeID != nil && row.ReferencedName != nil {
			ing.Recipe = &Ref{ID: *row.ReferencedRecipeID, Name: *row.ReferencedName, Slug: val(row.ReferencedSlug)}
		}
		out.Ingredients = append(out.Ingredients, ing)
	}

	instructions, err := q.ListRecipeInstructions(ctx, r.ID)
	if err != nil {
		return Recipe{}, err
	}
	links, err := q.ListRecipeInstructionLinks(ctx, r.ID)
	if err != nil {
		return Recipe{}, err
	}
	used := map[uuid.UUID][]uuid.UUID{}
	for _, l := range links {
		used[l.InstructionID] = append(used[l.InstructionID], l.IngredientID)
	}
	for _, row := range instructions {
		ids := used[row.ID]
		if ids == nil {
			ids = []uuid.UUID{}
		}
		out.Instructions = append(out.Instructions, Instruction{
			ID: row.ID, Title: row.Title, Summary: row.Summary, Text: row.Text,
			DurationSeconds: row.DurationSeconds, IngredientIDs: ids,
		})
	}

	notes, err := q.ListRecipeNotes(ctx, r.ID)
	if err != nil {
		return Recipe{}, err
	}
	for _, row := range notes {
		out.Notes = append(out.Notes, Note{ID: row.ID, Title: row.Title, Text: row.Text})
	}

	if out.Assets, err = q.ListRecipeAssets(ctx, r.ID); err != nil {
		return Recipe{}, err
	}
	if out.Assets == nil {
		out.Assets = []store.RecipeAsset{}
	}

	if out.CanEdit, err = canEdit(ctx, q, a, r); err != nil {
		return Recipe{}, err
	}
	out.CanDelete = a.owns(r)
	return out, nil
}

func val[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

// summarize adds the tags, categories and tools to recipes. It keeps the order.
func summarize(ctx context.Context, q *store.Queries, recipes []store.Recipe) ([]Summary, error) {
	out := make([]Summary, len(recipes))
	if len(recipes) == 0 {
		return out, nil
	}
	index := make(map[uuid.UUID]int, len(recipes))
	ids := make([]uuid.UUID, len(recipes))
	for i, r := range recipes {
		out[i] = Summary{Recipe: r, Tags: []Ref{}, Categories: []Ref{}, Tools: []Ref{}}
		index[r.ID] = i
		ids[i] = r.ID
	}
	tags, err := q.ListRecipeTags(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, t := range tags {
		s := &out[index[t.RecipeID]]
		s.Tags = append(s.Tags, Ref{ID: t.ID, Name: t.Name, Slug: t.Slug})
	}
	categories, err := q.ListRecipeCategories(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, t := range categories {
		s := &out[index[t.RecipeID]]
		s.Categories = append(s.Categories, Ref{ID: t.ID, Name: t.Name, Slug: t.Slug})
	}
	tools, err := q.ListRecipeTools(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, t := range tools {
		s := &out[index[t.RecipeID]]
		s.Tools = append(s.Tools, Ref{ID: t.ID, Name: t.Name, Slug: t.Slug})
	}
	return out, nil
}
