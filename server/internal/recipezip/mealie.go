package recipezip

import (
	"encoding/json"
	"math"
	"strings"
	"unicode"
)

// fields is a JSON object of a Mealie 3 export. An export from a zip file
// has keys such as recipe_yield. The same recipe from the API has keys
// such as recipeYield.
type fields map[string]any

func camel(key string) string {
	var b strings.Builder
	up := false
	for _, r := range key {
		switch {
		case r == '_':
			up = true
		case up:
			b.WriteRune(unicode.ToUpper(r))
			up = false
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// get gives the value of a key in the one or the other spelling.
func (f fields) get(key string) any {
	if v, ok := f[key]; ok {
		return v
	}
	return f[camel(key)]
}

func (f fields) text(key string) string {
	s, _ := f.get(key).(string)
	return s
}

func (f fields) number(key string) float64 {
	switch v := f.get(key).(type) {
	case float64:
		if !math.IsNaN(v) && !math.IsInf(v, 0) {
			return v
		}
	case string:
		var n json.Number = json.Number(strings.TrimSpace(v))
		if x, err := n.Float64(); err == nil && !math.IsNaN(x) && !math.IsInf(x, 0) {
			return x
		}
	}
	return 0
}

func (f fields) seconds(key string) *int32 {
	if n := f.number(key); n >= 1 && n <= math.MaxInt32 {
		s := int32(n)
		return &s
	}
	return nil
}

func (f fields) flag(key string, def bool) bool {
	if b, ok := f.get(key).(bool); ok {
		return b
	}
	return def
}

func (f fields) object(key string) fields {
	m, _ := f.get(key).(map[string]any)
	return m
}

func (f fields) objects(key string) []fields {
	list, _ := f.get(key).([]any)
	out := make([]fields, 0, len(list))
	for _, item := range list {
		if m, ok := item.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// names gives the name of each object of a list.
func (f fields) names(key string) []string {
	var out []string
	for _, item := range f.objects(key) {
		if name := strings.TrimSpace(item.text("name")); name != "" {
			out = append(out, name)
		}
	}
	return out
}

func mealieFood(f fields) *Food {
	if f == nil || strings.TrimSpace(f.text("name")) == "" {
		return nil
	}
	return &Food{Name: f.text("name"), PluralName: f.text("plural_name")}
}

// mealieNutrients are the nutrition fields of Mealie 3 and their names here.
var mealieNutrients = map[string]string{
	"calories": "calories", "carbohydrate_content": "carbohydrateContent", "cholesterol_content": "cholesterolContent",
	"fat_content": "fatContent", "fiber_content": "fiberContent", "protein_content": "proteinContent",
	"saturated_fat_content": "saturatedFatContent", "sodium_content": "sodiumContent", "sugar_content": "sugarContent",
	"trans_fat_content": "transFatContent", "unsaturated_fat_content": "unsaturatedFatContent",
}

// parseMealie reads the JSON of a recipe that Mealie 3 exported. Only a
// complete export is accepted: it has a slug, a group and a list of
// ingredients. Recipe data of another kind, such as schema.org data, gives
// ErrNotRecipe.
func parseMealie(data []byte) (Document, error) {
	var f fields
	if err := json.Unmarshal(data, &f); err != nil || f == nil {
		return Document{}, ErrNotRecipe
	}
	if _, ok := f["@context"]; ok {
		return Document{}, ErrNotRecipe
	}
	if _, ok := f["@type"]; ok {
		return Document{}, ErrNotRecipe
	}
	_, hasList := f.get("recipe_ingredient").([]any)
	if strings.TrimSpace(f.text("slug")) == "" || f.get("group_id") == nil || !hasList || strings.TrimSpace(f.text("name")) == "" {
		return Document{}, ErrNotRecipe
	}

	d := Document{
		Format: Format, Version: Version, Name: f.text("name"), Slug: f.text("slug"), Description: f.text("description"),
		PrepTime: f.text("prep_time"), PerformTime: f.text("perform_time"), TotalTime: f.text("total_time"),
		PrepSeconds: f.seconds("prep_time_seconds"), PerformSeconds: f.seconds("perform_time_seconds"),
		TotalSeconds: f.seconds("total_time_seconds"),
		Servings:     f.number("recipe_servings"), YieldQuantity: f.number("recipe_yield_quantity"),
		YieldText: f.text("recipe_yield"), SourceURL: f.text("org_url"),
		Tags: f.names("tags"), Categories: f.names("recipe_category"), Tools: f.names("tools"),
	}
	if d.SourceURL == "" {
		// The API writes this one key in its own way.
		d.SourceURL, _ = f["orgURL"].(string)
	}
	if n := f.object("nutrition"); n != nil {
		d.Nutrition = map[string]string{}
		for theirs, ours := range mealieNutrients {
			if v := strings.TrimSpace(n.text(theirs)); v != "" {
				d.Nutrition[ours] = v
			}
		}
	}
	if extras := f.object("extras"); len(extras) > 0 {
		d.Extras = extras
	}
	if s := f.object("settings"); s != nil {
		d.Settings = &Settings{
			Public: s.flag("public", false), ShowNutrition: s.flag("show_nutrition", false),
			ShowAssets: s.flag("show_assets", false), LandscapeView: s.flag("landscape_view", false),
			DisableComments: s.flag("disable_comments", false), Locked: s.flag("locked", false),
		}
	}
	for _, row := range f.objects("recipe_ingredient") {
		line := Ingredient{
			ID: row.text("reference_id"), Title: row.text("title"), Note: row.text("note"),
			OriginalText: row.text("original_text"), Food: mealieFood(row.object("food")),
		}
		// Mealie writes 0 for a line without a quantity.
		if q := row.number("quantity"); q > 0 {
			line.Quantity = &q
		}
		if u := row.object("unit"); u != nil && strings.TrimSpace(u.text("name")) != "" {
			line.Unit = &Unit{
				Name: u.text("name"), PluralName: u.text("plural_name"), Abbreviation: u.text("abbreviation"),
				PluralAbbreviation: u.text("plural_abbreviation"), UseAbbreviation: u.flag("use_abbreviation", false),
				Fraction: u.flag("fraction", true),
			}
		}
		if ref := row.object("referenced_recipe"); ref != nil && strings.TrimSpace(ref.text("name")) != "" {
			line.Recipe = &RecipeRef{Name: ref.text("name"), Slug: ref.text("slug")}
		}
		for _, sub := range row.objects("substitutions") {
			line.Substitutions = append(line.Substitutions, Substitution{Food: mealieFood(sub.object("substitute_food")), Note: sub.text("note")})
		}
		d.Ingredients = append(d.Ingredients, line)
	}
	for _, row := range f.objects("recipe_instructions") {
		step := Instruction{
			Title: row.text("title"), Summary: row.text("summary"), Text: row.text("text"),
			DurationSeconds: row.seconds("duration_seconds"),
		}
		for _, ref := range row.objects("ingredient_references") {
			if id := ref.text("reference_id"); id != "" {
				step.Ingredients = append(step.Ingredients, id)
			}
		}
		d.Instructions = append(d.Instructions, step)
	}
	for _, row := range f.objects("notes") {
		d.Notes = append(d.Notes, Note{Title: row.text("title"), Text: row.text("text")})
	}
	return d, nil
}
