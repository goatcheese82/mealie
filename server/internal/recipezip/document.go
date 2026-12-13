// Package recipezip writes a recipe to a file that another Mealie server
// can read, and reads such a file.
//
// The file is a zip archive. It has recipe.json, the picture of the recipe
// and the files that are attached to it. recipe.json names its tags, units
// and foods instead of their ids, because ids are different on each server.
// The package also reads the recipe files that Mealie 3 exports.
package recipezip

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/zipsafe"
)

// Format and Version are the first fields of recipe.json.
const (
	Format  = "mealie-recipe"
	Version = 1
)

// The names of the files in an archive.
const (
	documentName = "recipe.json"
	imageName    = "image.webp"
	assetDir     = "assets/"
)

// The limits of a saved recipe. They are the limits of the recipe API, so
// that an imported recipe can always be edited and saved again.
const (
	maxName             = 256
	maxDescription      = 10000
	maxTime             = 64
	maxYieldText        = 128
	maxURL              = 2048
	maxAmount           = 64
	maxHeading          = 256
	maxLine             = 2048
	maxText             = 20000
	maxIngredients      = 500
	maxSteps            = 500
	maxNotes            = 100
	maxOrganizers       = 100
	maxOrganizer        = 128
	maxSubstitutions    = 20
	maxSubstitutionNote = 512
	maxExtrasBytes      = 64 << 10
)

var (
	// ErrNotRecipe means the data is not a recipe file that this package reads.
	ErrNotRecipe = errors.New("recipezip: not a recipe file")
	// ErrNewerVersion means a newer Mealie wrote the file.
	ErrNewerVersion = errors.New("recipezip: the file is from a newer version")
	// ErrTooLarge means the archive or one of its files is over a limit.
	// A reader of a picture or an attached file gives it too.
	ErrTooLarge = zipsafe.ErrTooLarge
)

// Document is the content of recipe.json.
type Document struct {
	Format  string `json:"format"`
	Version int    `json:"version"`
	Name    string `json:"name"`
	// Slug is the slug that the recipe had. A reader does not use it.
	Slug           string            `json:"slug,omitempty"`
	Description    string            `json:"description,omitempty"`
	PrepTime       string            `json:"prepTime,omitempty"`
	PerformTime    string            `json:"performTime,omitempty"`
	TotalTime      string            `json:"totalTime,omitempty"`
	PrepSeconds    *int32            `json:"prepSeconds,omitempty"`
	PerformSeconds *int32            `json:"performSeconds,omitempty"`
	TotalSeconds   *int32            `json:"totalSeconds,omitempty"`
	Servings       float64           `json:"servings,omitempty"`
	YieldQuantity  float64           `json:"yieldQuantity,omitempty"`
	YieldText      string            `json:"yieldText,omitempty"`
	SourceURL      string            `json:"sourceUrl,omitempty"`
	Nutrition      map[string]string `json:"nutrition,omitempty"`
	Extras         map[string]any    `json:"extras,omitempty"`
	Settings       *Settings         `json:"settings,omitempty"`
	Tags           []string          `json:"tags,omitempty"`
	Categories     []string          `json:"categories,omitempty"`
	Tools          []string          `json:"tools,omitempty"`
	Ingredients    []Ingredient      `json:"ingredients,omitempty"`
	Instructions   []Instruction     `json:"instructions,omitempty"`
	Notes          []Note            `json:"notes,omitempty"`
	// Image is the name of the picture in the archive, or empty.
	Image  string  `json:"image,omitempty"`
	Assets []Asset `json:"assets,omitempty"`
}

// Settings are the switches of a recipe.
type Settings struct {
	Public          bool `json:"public"`
	ShowNutrition   bool `json:"showNutrition"`
	ShowAssets      bool `json:"showAssets"`
	LandscapeView   bool `json:"landscapeView"`
	DisableComments bool `json:"disableComments"`
	Locked          bool `json:"locked"`
}

// Unit is a unit by its names.
type Unit struct {
	Name               string `json:"name"`
	PluralName         string `json:"pluralName,omitempty"`
	Abbreviation       string `json:"abbreviation,omitempty"`
	PluralAbbreviation string `json:"pluralAbbreviation,omitempty"`
	UseAbbreviation    bool   `json:"useAbbreviation,omitempty"`
	Fraction           bool   `json:"fraction"`
}

// Food is a food by its names.
type Food struct {
	Name       string `json:"name"`
	PluralName string `json:"pluralName,omitempty"`
}

// RecipeRef names another recipe that is used as an ingredient.
type RecipeRef struct {
	Name string `json:"name"`
	Slug string `json:"slug,omitempty"`
}

// Substitution is something that can replace an ingredient.
type Substitution struct {
	Food *Food  `json:"food,omitempty"`
	Note string `json:"note,omitempty"`
}

// Ingredient is one line of the ingredient list.
type Ingredient struct {
	// ID connects the line to the steps that use it. It has a meaning
	// only inside the file.
	ID            string         `json:"id,omitempty"`
	Title         string         `json:"title,omitempty"`
	Quantity      *float64       `json:"quantity,omitempty"`
	Unit          *Unit          `json:"unit,omitempty"`
	Food          *Food          `json:"food,omitempty"`
	Note          string         `json:"note,omitempty"`
	OriginalText  string         `json:"originalText,omitempty"`
	Recipe        *RecipeRef     `json:"recipe,omitempty"`
	Substitutions []Substitution `json:"substitutions,omitempty"`
}

// Instruction is one step.
type Instruction struct {
	Title           string `json:"title,omitempty"`
	Summary         string `json:"summary,omitempty"`
	Text            string `json:"text,omitempty"`
	DurationSeconds *int32 `json:"durationSeconds,omitempty"`
	// Ingredients has the ids of the lines that the step uses.
	Ingredients []string `json:"ingredients,omitempty"`
}

// Note is a note below the recipe.
type Note struct {
	Title string `json:"title,omitempty"`
	Text  string `json:"text,omitempty"`
}

// Asset is a file that is attached to the recipe.
type Asset struct {
	// Name is what people see.
	Name string `json:"name"`
	// FileName is the name that the file has when a person downloads it.
	FileName string `json:"fileName"`
	// File is the name of the file in the archive.
	File string `json:"file"`
}

// FromRecipe makes the document of a saved recipe. The caller sets Image
// and the File of each asset.
func FromRecipe(r recipes.Recipe) Document {
	d := Document{
		Format: Format, Version: Version, Name: r.Name, Slug: r.Slug, Description: r.Description,
		PrepTime: r.PrepTime, PerformTime: r.PerformTime, TotalTime: r.TotalTime,
		PrepSeconds: r.PrepSeconds, PerformSeconds: r.PerformSeconds, TotalSeconds: r.TotalSeconds,
		Servings: r.Servings, YieldQuantity: r.YieldQuantity, YieldText: r.YieldText, SourceURL: r.SourceUrl,
		Settings: &Settings{
			Public: r.IsPublic, ShowNutrition: r.ShowNutrition, ShowAssets: r.ShowAssets,
			LandscapeView: r.LandscapeView, DisableComments: r.DisableComments, Locked: r.Locked,
		},
	}
	// The stored documents are objects that this server wrote. One that
	// does not read is left out.
	_ = json.Unmarshal(r.Nutrition, &d.Nutrition)
	_ = json.Unmarshal(r.Extras, &d.Extras)
	for _, t := range r.Tags {
		d.Tags = append(d.Tags, t.Name)
	}
	for _, c := range r.Categories {
		d.Categories = append(d.Categories, c.Name)
	}
	for _, t := range r.Tools {
		d.Tools = append(d.Tools, t.Name)
	}
	for _, ing := range r.Ingredients {
		line := Ingredient{
			ID: ing.ID.String(), Title: ing.Title, Quantity: ing.Quantity, Note: ing.Note, OriginalText: ing.OriginalText,
		}
		if u := ing.Unit; u != nil {
			line.Unit = &Unit{
				Name: u.Name, PluralName: u.PluralName, Abbreviation: u.Abbreviation,
				PluralAbbreviation: u.PluralAbbreviation, UseAbbreviation: u.UseAbbreviation, Fraction: u.Fraction,
			}
		}
		if f := ing.Food; f != nil {
			line.Food = &Food{Name: f.Name, PluralName: f.PluralName}
		}
		if ref := ing.Recipe; ref != nil {
			line.Recipe = &RecipeRef{Name: ref.Name, Slug: ref.Slug}
		}
		for _, sub := range ing.Substitutions {
			s := Substitution{Note: sub.Note}
			if sub.FoodID != nil {
				s.Food = &Food{Name: sub.FoodName, PluralName: sub.FoodPluralName}
			}
			line.Substitutions = append(line.Substitutions, s)
		}
		d.Ingredients = append(d.Ingredients, line)
	}
	for _, st := range r.Instructions {
		step := Instruction{Title: st.Title, Summary: st.Summary, Text: st.Text, DurationSeconds: st.DurationSeconds}
		for _, id := range st.IngredientIDs {
			step.Ingredients = append(step.Ingredients, id.String())
		}
		d.Instructions = append(d.Instructions, step)
	}
	for _, n := range r.Notes {
		d.Notes = append(d.Notes, Note{Title: n.Title, Text: n.Text})
	}
	return d
}

// ParseDocument reads recipe.json, or the JSON of a recipe that Mealie 3
// exported. It gives ErrNotRecipe for other data.
func ParseDocument(data []byte) (Document, error) {
	var head struct {
		Format  string `json:"format"`
		Version int    `json:"version"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return Document{}, ErrNotRecipe
	}
	if head.Format != Format {
		return parseMealie(data)
	}
	if head.Version > Version {
		return Document{}, ErrNewerVersion
	}
	var d Document
	if err := json.Unmarshal(data, &d); err != nil {
		return Document{}, fmt.Errorf("%w: %v", ErrNotRecipe, err)
	}
	if strings.TrimSpace(d.Name) == "" {
		return Document{}, ErrNotRecipe
	}
	return d, nil
}

// IsDocument tells if the text looks like the JSON of a recipe file. It is
// for a caller that gets text that can also be a web page.
func IsDocument(text string) bool {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "{") {
		return false
	}
	_, err := ParseDocument([]byte(text))
	return err == nil || errors.Is(err, ErrNewerVersion)
}

// clip cuts text to max bytes at a character boundary.
func clip(text string, max int) string {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\x00", ""))
	if len(text) <= max {
		return text
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return strings.TrimSpace(text[:cut])
}

// Text gives the line as a cook writes it, for a server that does not
// have the unit or the food of the line.
func (ing Ingredient) Text() string {
	if text := strings.TrimSpace(ing.OriginalText); text != "" {
		return text
	}
	var parts []string
	many := ing.Quantity != nil && *ing.Quantity > 1
	if ing.Quantity != nil && *ing.Quantity > 0 {
		parts = append(parts, strconv.FormatFloat(float64(int64(*ing.Quantity*1000+0.5))/1000, 'f', -1, 64))
	}
	if u := ing.Unit; u != nil {
		name, plural := u.Name, u.PluralName
		if u.UseAbbreviation && u.Abbreviation != "" {
			name, plural = u.Abbreviation, u.PluralAbbreviation
		}
		if many && plural != "" {
			name = plural
		}
		parts = append(parts, name)
	}
	switch {
	case ing.Food != nil:
		name := ing.Food.Name
		if many && ing.Unit == nil && ing.Food.PluralName != "" {
			name = ing.Food.PluralName
		}
		parts = append(parts, name)
	case ing.Recipe != nil:
		parts = append(parts, ing.Recipe.Name)
	}
	text := strings.Join(parts, " ")
	if note := strings.TrimSpace(ing.Note); note != "" {
		if text == "" {
			return note
		}
		return text + ", " + note
	}
	return text
}
