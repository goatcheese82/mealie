package scrape

import (
	"strings"

	"github.com/goatcheese82/mealie/server/internal/recipes"
)

// TextLine is an ingredient, a step or a note as text.
type TextLine struct {
	// Title is the heading of a section, on the first line of the section.
	Title string
	Text  string
}

// Fields is a recipe as plain text, for a source that is not a web page
// with recipe data: a photo, a document or a video that a model read.
type Fields struct {
	Name        string
	Description string
	// Yield is text such as "4 servings" or "12 cookies".
	Yield string
	// The times are text such as "PT1H30M", "45 minutes" or "overnight".
	PrepTime     string
	PerformTime  string
	TotalTime    string
	Ingredients  []TextLine
	Instructions []TextLine
	Notes        []TextLine
	// Nutrition has the names that a recipe keeps, such as proteinContent.
	Nutrition map[string]string
	// SourceURL is where the recipe is from, or empty.
	SourceURL string
	// ImageURL is the address of a picture of the recipe, or empty.
	ImageURL string
}

// maxTimeText is the longest time that a recipe keeps as text.
const maxTimeText = 64

// timeOf gives a time for a recipe: seconds when the text is clearly one
// duration, and the text when it is not.
func timeOf(text string) (string, *int32) {
	text = clean(text)
	if s := recipes.ParseDuration(text); s != nil {
		if strings.HasPrefix(strings.ToUpper(text), "P") {
			// An ISO 8601 duration is not text for a cook.
			return "", s
		}
		return limit(text, maxTimeText), s
	}
	return limit(text, maxTimeText), nil
}

// Draft makes a draft from the fields, within the limits of a saved recipe.
// A draft without a name is not usable: the caller gives it one.
func (f Fields) Draft() Draft {
	in := recipes.Input{
		Name:        limit(clean(f.Name), maxName),
		Description: limit(strings.TrimSpace(f.Description), maxDescription),
		Nutrition:   map[string]string{},
	}
	in.PrepTime, in.PrepSeconds = timeOf(f.PrepTime)
	in.PerformTime, in.PerformSeconds = timeOf(f.PerformTime)
	in.TotalTime, in.TotalSeconds = timeOf(f.TotalTime)
	in.Servings, in.YieldQuantity, in.YieldText = parseYield(f.Yield)
	if u := absolute(f.SourceURL, ""); u != "" {
		in.SourceURL = u
	}
	for _, key := range nutrients {
		if v := clean(f.Nutrition[key]); v != "" {
			in.Nutrition[key] = limit(v, maxAmount)
		}
	}
	in.Ingredients = []recipes.IngredientInput{}
	for _, l := range f.Ingredients {
		line := limit(clean(l.Text), maxLine)
		if line == "" || len(in.Ingredients) >= maxIngredients {
			continue
		}
		in.Ingredients = append(in.Ingredients, recipes.IngredientInput{
			Title: limit(clean(l.Title), maxHeading), Note: line, OriginalText: line,
		})
	}
	in.Instructions = []recipes.InstructionInput{}
	for _, l := range f.Instructions {
		text := limit(strings.TrimSpace(l.Text), maxText)
		if text == "" || len(in.Instructions) >= maxSteps {
			continue
		}
		in.Instructions = append(in.Instructions, recipes.InstructionInput{Title: limit(clean(l.Title), maxHeading), Text: text})
	}
	in.Notes = []recipes.NoteInput{}
	for _, l := range f.Notes {
		text := limit(strings.TrimSpace(l.Text), maxText)
		if text == "" || len(in.Notes) >= maxNotes {
			continue
		}
		in.Notes = append(in.Notes, recipes.NoteInput{Title: limit(clean(l.Title), maxHeading), Text: text})
	}
	return Draft{
		Recipe:   in,
		ImageURL: absolute(f.ImageURL, ""),
		Tags:     []string{}, Categories: []string{}, Tools: []string{},
		Stub: len(in.Ingredients) == 0 && len(in.Instructions) == 0,
	}
}
