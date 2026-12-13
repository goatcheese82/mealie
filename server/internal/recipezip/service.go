package recipezip

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"strings"

	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/catalog"
	"github.com/goatcheese82/mealie/server/internal/ingredient"
	"github.com/goatcheese82/mealie/server/internal/media"
	"github.com/goatcheese82/mealie/server/internal/recipes"
)

// Warning tells what an import could not do. The recipe is saved all the same.
type Warning string

const (
	// WarnImageFailed means the picture was not saved.
	WarnImageFailed Warning = "image_failed"
	// WarnAssetFailed means that one or more attached files were not saved.
	WarnAssetFailed Warning = "asset_failed"
	// WarnIngredientsAsText means that one or more ingredient lines are
	// saved as text, because the group does not have their unit, food or
	// recipe and the person may not make it.
	WarnIngredientsAsText Warning = "ingredients_as_text"
)

// Result is a saved recipe and what did not work.
type Result struct {
	Recipe   recipes.Recipe
	Warnings []Warning
}

// Service exports and imports recipe files.
type Service struct {
	recipes     *recipes.Service
	catalog     *catalog.Service
	ingredients *ingredient.Service
	log         *slog.Logger
}

// NewService returns a Service.
func NewService(r *recipes.Service, c *catalog.Service, i *ingredient.Service, log *slog.Logger) *Service {
	return &Service{recipes: r, catalog: c, ingredients: i, log: log}
}

// Export is a recipe with its files open, ready to write.
type Export struct {
	// Slug is the slug of the recipe, for the name of the file.
	Slug     string
	Document Document
	image    io.ReadCloser
	assets   []io.ReadCloser
}

// Close closes the files of the recipe.
func (e *Export) Close() {
	if e.image != nil {
		e.image.Close()
	}
	for _, f := range e.assets {
		f.Close()
	}
}

// WriteZip writes the archive. Call it one time.
func (e *Export) WriteZip(w io.Writer) error {
	var image io.Reader
	if e.image != nil {
		image = e.image
	}
	assets := make([]io.Reader, len(e.assets))
	for i, f := range e.assets {
		assets[i] = f
	}
	return Write(w, e.Document, image, assets)
}

// Export loads a recipe that the actor can see. With files, it also opens
// the picture and the attached files; the caller must then call Close.
func (s *Service) Export(ctx context.Context, a recipes.Actor, id uuid.UUID, files bool) (*Export, error) {
	r, err := s.recipes.Get(ctx, a, id)
	if err != nil {
		return nil, err
	}
	e := &Export{Slug: r.Slug, Document: FromRecipe(r)}
	if !files {
		return e, nil
	}
	if r.ImageVersion != nil {
		f, err := s.recipes.Image(ctx, a, id, media.Original)
		switch {
		case err == nil:
			e.image = f
		case errors.Is(err, recipes.ErrNotFound):
			// The picture was removed after the recipe was loaded.
		default:
			return nil, err
		}
	}
	for _, asset := range r.Assets {
		_, f, err := s.recipes.Asset(ctx, a, id, asset.ID)
		if errors.Is(err, recipes.ErrNotFound) {
			continue
		}
		if err != nil {
			e.Close()
			return nil, err
		}
		e.assets = append(e.assets, f)
		e.Document.Assets = append(e.Document.Assets, Asset{Name: asset.Name, FileName: asset.FileName})
	}
	return e, nil
}

// Import saves the recipe of an archive for the actor, with its picture
// and its attached files. See ImportDocument for create.
func (s *Service) Import(ctx context.Context, a recipes.Actor, ar *Archive, create bool) (Result, error) {
	res, err := s.ImportDocument(ctx, a, ar.Document, create)
	if err != nil {
		return Result{}, err
	}
	id := res.Recipe.ID
	if ar.HasImage() {
		// The recipe is saved. A picture that does not work is a warning.
		if err := s.setImage(ctx, a, id, ar); err != nil {
			s.log.WarnContext(ctx, "the picture of an imported recipe file was not saved", "recipe", id, "error", err)
			res.Warnings = append(res.Warnings, WarnImageFailed)
		}
	}
	failed := false
	for i, asset := range ar.Document.Assets {
		if err := s.addAsset(ctx, a, id, ar, i, asset); err != nil {
			s.log.WarnContext(ctx, "a file of an imported recipe file was not saved", "recipe", id, "file", asset.FileName, "error", err)
			failed = true
		}
	}
	if failed {
		res.Warnings = append(res.Warnings, WarnAssetFailed)
	}
	if ar.HasImage() || len(ar.Document.Assets) > 0 {
		if res.Recipe, err = s.recipes.Get(ctx, a, id); err != nil {
			return Result{}, err
		}
	}
	return res, nil
}

func (s *Service) setImage(ctx context.Context, a recipes.Actor, id uuid.UUID, ar *Archive) error {
	f, err := ar.Image()
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = s.recipes.SetImage(ctx, a, id, f)
	return err
}

func (s *Service) addAsset(ctx context.Context, a recipes.Actor, id uuid.UUID, ar *Archive, i int, asset Asset) error {
	f, err := ar.Asset(i)
	if err != nil {
		return err
	}
	defer f.Close()
	fileName := asset.FileName
	if strings.TrimSpace(fileName) == "" {
		fileName = asset.File
	}
	_, err = s.recipes.AddAsset(ctx, a, id, clip(asset.Name, 128), fileName, f)
	return err
}

// ImportDocument saves the recipe of a document for the actor. The names
// in the document find the tags, categories, tools, units and foods of
// the group. With create, a name that the group does not have becomes a
// new item. Without it, a tag, category or tool is left out, and an
// ingredient line with such a unit or food is saved as text.
func (s *Service) ImportDocument(ctx context.Context, a recipes.Actor, d Document, create bool) (Result, error) {
	sc := catalog.Scope{GroupID: a.GroupID, HouseholdID: a.HouseholdID}
	index, err := s.ingredients.Index(ctx, a.GroupID)
	if err != nil {
		return Result{}, err
	}
	m := &mapper{s: s, ctx: ctx, a: a, sc: sc, index: index, create: create, units: map[string]*uuid.UUID{}, foods: map[string]*uuid.UUID{}, keys: map[string]uuid.UUID{}}
	in, err := m.input(d)
	if err != nil {
		return Result{}, err
	}
	for kind, names := range map[catalog.Kind]struct {
		names []string
		ids   *[]uuid.UUID
	}{
		catalog.Tags: {d.Tags, &in.TagIDs}, catalog.Categories: {d.Categories, &in.CategoryIDs}, catalog.Tools: {d.Tools, &in.ToolIDs},
	} {
		list := names.names
		if len(list) > maxOrganizers {
			list = list[:maxOrganizers]
		}
		if *names.ids, err = s.catalog.EnsureOrganizers(ctx, kind, sc, list, create); err != nil {
			return Result{}, err
		}
	}
	saved, err := s.recipes.Create(ctx, a, in)
	if err != nil {
		return Result{}, err
	}
	res := Result{Recipe: saved, Warnings: []Warning{}}
	if m.asText {
		res.Warnings = append(res.Warnings, WarnIngredientsAsText)
	}
	return res, nil
}

// mapper changes a document into the input of a recipe for one group.
type mapper struct {
	s      *Service
	ctx    context.Context
	a      recipes.Actor
	sc     catalog.Scope
	index  *ingredient.Index
	create bool
	// units and foods remember what a name gave, so each name is looked
	// up or made one time. A nil id means the group does not have it.
	units map[string]*uuid.UUID
	foods map[string]*uuid.UUID
	// keys gives each line id of the document an id for this import.
	keys map[string]uuid.UUID
	// asText is true when a line was saved as text.
	asText bool
}

func nameKey(name string) string { return strings.ToLower(strings.Join(strings.Fields(name), " ")) }

func positive(n float64) float64 {
	if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 || n > 1e9 {
		return 0
	}
	return n
}

func seconds(n *int32) *int32 {
	if n == nil || *n <= 0 {
		return nil
	}
	return n
}

// nutrients are the nutrition fields that a recipe keeps.
var nutrients = map[string]bool{
	"calories": true, "carbohydrateContent": true, "cholesterolContent": true, "fatContent": true, "fiberContent": true,
	"proteinContent": true, "saturatedFatContent": true, "sodiumContent": true, "sugarContent": true,
	"transFatContent": true, "unsaturatedFatContent": true,
}

func (m *mapper) input(d Document) (recipes.Input, error) {
	in := recipes.Input{
		Name: clip(d.Name, maxName), Description: clip(d.Description, maxDescription),
		PrepTime: clip(d.PrepTime, maxTime), PerformTime: clip(d.PerformTime, maxTime), TotalTime: clip(d.TotalTime, maxTime),
		PrepSeconds: seconds(d.PrepSeconds), PerformSeconds: seconds(d.PerformSeconds), TotalSeconds: seconds(d.TotalSeconds),
		Servings: positive(d.Servings), YieldQuantity: positive(d.YieldQuantity), YieldText: clip(d.YieldText, maxYieldText),
		SourceURL: clip(d.SourceURL, maxURL), Nutrition: map[string]string{},
	}
	for k, v := range d.Nutrition {
		if nutrients[k] {
			in.Nutrition[k] = clip(v, maxAmount)
		}
	}
	// Extras that are too large to be data for an integration are left out.
	if raw, err := json.Marshal(d.Extras); err == nil && len(raw) <= maxExtrasBytes {
		in.Extras = d.Extras
	}
	if s := d.Settings; s != nil {
		in.Settings = &recipes.Settings{
			Public: s.Public, ShowNutrition: s.ShowNutrition, ShowAssets: s.ShowAssets,
			LandscapeView: s.LandscapeView, DisableComments: s.DisableComments, Locked: s.Locked,
		}
	}
	lines := d.Ingredients
	if len(lines) > maxIngredients {
		lines = lines[:maxIngredients]
	}
	for _, line := range lines {
		ing, err := m.ingredient(line)
		if err != nil {
			return recipes.Input{}, err
		}
		in.Ingredients = append(in.Ingredients, ing)
	}
	steps := d.Instructions
	if len(steps) > maxSteps {
		steps = steps[:maxSteps]
	}
	for _, st := range steps {
		step := recipes.InstructionInput{
			Title: clip(st.Title, maxHeading), Summary: clip(st.Summary, maxHeading), Text: clip(st.Text, maxText),
			DurationSeconds: seconds(st.DurationSeconds),
		}
		seen := map[uuid.UUID]bool{}
		for _, key := range st.Ingredients {
			if id, ok := m.keys[key]; ok && !seen[id] {
				seen[id] = true
				step.IngredientIDs = append(step.IngredientIDs, id)
			}
		}
		in.Instructions = append(in.Instructions, step)
	}
	notes := d.Notes
	if len(notes) > maxNotes {
		notes = notes[:maxNotes]
	}
	for _, n := range notes {
		in.Notes = append(in.Notes, recipes.NoteInput{Title: clip(n.Title, maxHeading), Text: clip(n.Text, maxText)})
	}
	return in, nil
}

func (m *mapper) ingredient(line Ingredient) (recipes.IngredientInput, error) {
	in := recipes.IngredientInput{Title: clip(line.Title, maxHeading)}
	if line.ID != "" {
		id, ok := m.keys[line.ID]
		if !ok {
			id = uuid.Must(uuid.NewV7())
			m.keys[line.ID] = id
		}
		in.ID = &id
	}
	unitID, okUnit, err := m.unit(line.Unit)
	if err != nil {
		return in, err
	}
	foodID, okFood, err := m.food(line.Food)
	if err != nil {
		return in, err
	}
	recipeID, okRecipe, err := m.recipe(line.Recipe)
	if err != nil {
		return in, err
	}
	if okUnit && okFood && okRecipe {
		if q := line.Quantity; q != nil && positive(*q) > 0 {
			in.Quantity = q
		}
		in.UnitID, in.FoodID, in.ReferencedRecipeID = unitID, foodID, recipeID
		in.Note, in.OriginalText = clip(line.Note, maxLine), clip(line.OriginalText, maxLine)
	} else {
		// The group does not have all of the line, so the line stays as
		// the cook wrote it. The ingredient reader can read it later.
		m.asText = true
		text := clip(line.Text(), maxLine)
		in.Note, in.OriginalText = text, text
	}
	subs := line.Substitutions
	if len(subs) > maxSubstitutions {
		subs = subs[:maxSubstitutions]
	}
	for _, sub := range subs {
		id, ok, err := m.food(sub.Food)
		if err != nil {
			return in, err
		}
		note := clip(sub.Note, maxSubstitutionNote)
		if !ok {
			// The name of the food stays in the note.
			note = clip(strings.TrimSuffix(sub.Food.Name+", "+note, ", "), maxSubstitutionNote)
		}
		in.Substitutions = append(in.Substitutions, catalog.SubstitutionInput{FoodID: id, Note: note})
	}
	return in, nil
}

// unit finds or makes the unit. ok is false when the group does not have
// the unit and it was not made.
func (m *mapper) unit(u *Unit) (id *uuid.UUID, ok bool, err error) {
	if u == nil || strings.TrimSpace(u.Name) == "" {
		return nil, true, nil
	}
	key := nameKey(u.Name)
	if id, done := m.units[key]; done {
		return id, id != nil, nil
	}
	if found := m.index.UnitNamed(u.Name); found != nil {
		id = &found.ID
	} else if m.create && len(strings.TrimSpace(u.Name)) <= maxOrganizer {
		made, err := m.s.catalog.CreateUnit(m.ctx, m.sc, catalog.UnitInput{
			Name: u.Name, PluralName: clip(u.PluralName, maxOrganizer), Abbreviation: clip(u.Abbreviation, 32),
			PluralAbbreviation: clip(u.PluralAbbreviation, 32), UseAbbreviation: u.UseAbbreviation, Fraction: u.Fraction,
		})
		switch {
		case err == nil:
			id = &made.ID
		case errors.Is(err, catalog.ErrNameTaken):
			// The group has a unit with a name that the index spells in another way.
		default:
			return nil, false, err
		}
	}
	m.units[key] = id
	return id, id != nil, nil
}

// food finds or makes the food. See unit.
func (m *mapper) food(f *Food) (id *uuid.UUID, ok bool, err error) {
	if f == nil || strings.TrimSpace(f.Name) == "" {
		return nil, true, nil
	}
	key := nameKey(f.Name)
	if id, done := m.foods[key]; done {
		return id, id != nil, nil
	}
	if found := m.index.FoodNamed(f.Name); found != nil {
		id = &found.ID
	} else if m.create && len(strings.TrimSpace(f.Name)) <= maxOrganizer {
		made, err := m.s.catalog.CreateFood(m.ctx, m.sc, catalog.FoodInput{Name: f.Name, PluralName: clip(f.PluralName, maxOrganizer)})
		switch {
		case err == nil:
			id = &made.ID
		case errors.Is(err, catalog.ErrNameTaken):
		default:
			return nil, false, err
		}
	}
	m.foods[key] = id
	return id, id != nil, nil
}

// recipe finds the recipe that a line uses as its ingredient. The slug
// and the name must be the same, so a line never points at another
// recipe that only has the same slug.
func (m *mapper) recipe(ref *RecipeRef) (id *uuid.UUID, ok bool, err error) {
	if ref == nil || strings.TrimSpace(ref.Name) == "" {
		return nil, true, nil
	}
	if strings.TrimSpace(ref.Slug) == "" || len(ref.Slug) > 128 {
		return nil, false, nil
	}
	found, err := m.s.recipes.GetBySlug(m.ctx, m.a, ref.Slug)
	if errors.Is(err, recipes.ErrNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if !strings.EqualFold(strings.TrimSpace(found.Name), strings.TrimSpace(ref.Name)) {
		return nil, false, nil
	}
	return &found.ID, true, nil
}
