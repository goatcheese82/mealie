package appimport

import (
	"encoding/json"
	"errors"
	"io"
	"path"
	"strconv"
	"strings"

	"github.com/goatcheese82/mealie/server/internal/scrape"
)

// tandoorRecipe is the recipe.json of an export of Tandoor Recipes.
type tandoorRecipe struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Keywords    []struct {
		Name string `json:"name"`
	} `json:"keywords"`
	Steps        []tandoorStep `json:"steps"`
	WorkingTime  float64       `json:"working_time"`
	WaitingTime  float64       `json:"waiting_time"`
	Servings     float64       `json:"servings"`
	ServingsText string        `json:"servings_text"`
	SourceURL    string        `json:"source_url"`
	Nutrition    *struct {
		Calories      any `json:"calories"`
		Carbohydrates any `json:"carbohydrates"`
		Fats          any `json:"fats"`
		Proteins      any `json:"proteins"`
	} `json:"nutrition"`
}

type tandoorStep struct {
	Name        string              `json:"name"`
	Instruction string              `json:"instruction"`
	Ingredients []tandoorIngredient `json:"ingredients"`
}

type tandoorIngredient struct {
	Food *struct {
		Name       string `json:"name"`
		PluralName string `json:"plural_name"`
	} `json:"food"`
	Unit *struct {
		Name       string `json:"name"`
		PluralName string `json:"plural_name"`
	} `json:"unit"`
	Amount   float64 `json:"amount"`
	Note     string  `json:"note"`
	IsHeader bool    `json:"is_header"`
	NoAmount bool    `json:"no_amount"`
}

// readTandoor reads an export of Tandoor Recipes: a zip file of zip files,
// one for each recipe, each with recipe.json and image.jpg. The zip file of
// one recipe works too.
func readTandoor(r io.ReaderAt, size int64, fn func(Recipe) error) error {
	a, err := openArchive(r, size, newBudget())
	if err != nil {
		return err
	}
	if a.byName["recipe.json"] != nil {
		return fn(tandoorArchive(a, "recipe"))
	}
	for _, f := range a.withExt(".zip") {
		name := strings.TrimSuffix(path.Base(f.Name), path.Ext(f.Name))
		inner, err := a.nested(f)
		var rec Recipe
		switch {
		case errors.Is(err, ErrTooLarge):
			return err
		case err != nil:
			rec = problem(name, errRecipe("the zip file of the recipe is damaged"))
		default:
			rec = tandoorArchive(inner, name)
		}
		if err := fn(rec); err != nil {
			return err
		}
	}
	return nil
}

func tandoorArchive(a *archive, name string) Recipe {
	var file string
	for _, f := range a.withExt(".json") {
		file = f.Name
		break
	}
	data, err := a.readName(file)
	if err != nil || data == nil {
		return problem(name, errRecipe("the zip file of the recipe has no recipe.json"))
	}
	var t tandoorRecipe
	if err := json.Unmarshal(data, &t); err != nil {
		return problem(name, errRecipe("recipe.json is not a recipe: %v", err))
	}
	f := scrape.Fields{
		Name: t.Name, Description: t.Description, SourceURL: t.SourceURL,
		PerformTime: minutesOf(t.WorkingTime), TotalTime: minutesOf(t.WorkingTime + t.WaitingTime),
		Yield: tandoorYield(t.Servings, t.ServingsText), Nutrition: map[string]string{},
	}
	for _, step := range t.Steps {
		if text := strings.TrimSpace(step.Instruction); text != "" {
			f.Instructions = append(f.Instructions, scrape.TextLine{Text: text})
		}
		title := strings.TrimSpace(step.Name)
		for _, ing := range step.Ingredients {
			if ing.IsHeader {
				title = ingredientText(ing)
				continue
			}
			if line := ingredientText(ing); line != "" {
				f.Ingredients = append(f.Ingredients, scrape.TextLine{Title: title, Text: line})
				title = ""
			}
		}
	}
	if n := t.Nutrition; n != nil {
		for key, v := range map[string]any{
			"calories": n.Calories, "carbohydrateContent": n.Carbohydrates, "fatContent": n.Fats, "proteinContent": n.Proteins,
		} {
			if s := numberText(v); s != "" {
				f.Nutrition[key] = s
			}
		}
	}
	var tags []string
	for _, k := range t.Keywords {
		tags = append(tags, k.Name)
	}
	rec := Recipe{Name: name, Image: folderImage(a, ".", "image")}
	if t.Name != "" {
		rec.Name = t.Name
	}
	rec.Draft = draft(f, tags, nil)
	return rec
}

// tandoorYield gives the yield as text: "4 servings", or the number and
// the text that Tandoor has for it, such as "12 cookies".
func tandoorYield(n float64, text string) string {
	text = strings.TrimSpace(text)
	if n <= 0 {
		return text
	}
	if text == "" {
		text = "servings"
	}
	return strconv.FormatFloat(n, 'f', -1, 64) + " " + text
}

// ingredientText writes an ingredient of Tandoor as a line: the amount,
// the unit, the food and the note.
func ingredientText(ing tandoorIngredient) string {
	var parts []string
	plural := ing.Amount > 1
	if !ing.NoAmount && ing.Amount > 0 {
		parts = append(parts, strconv.FormatFloat(ing.Amount, 'f', -1, 64))
	}
	if u := ing.Unit; u != nil {
		parts = append(parts, pick(u.Name, u.PluralName, plural))
	}
	if food := ing.Food; food != nil {
		parts = append(parts, pick(food.Name, food.PluralName, plural && ing.Unit == nil))
	}
	if note := strings.TrimSpace(ing.Note); note != "" {
		if len(parts) > 0 {
			note = "(" + note + ")"
		}
		parts = append(parts, note)
	}
	return oneLine(strings.Join(parts, " "))
}

func pick(one, many string, plural bool) string {
	if plural && strings.TrimSpace(many) != "" {
		return many
	}
	return one
}

// numberText gives a number of JSON, or a string, as text.
func numberText(v any) string {
	switch n := v.(type) {
	case float64:
		if n <= 0 {
			return ""
		}
		return strconv.FormatFloat(n, 'f', -1, 64)
	case string:
		return strings.TrimSpace(n)
	}
	return ""
}
