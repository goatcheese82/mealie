package ai

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// The prompts are the prompts of Mealie 3, with small changes for the
// answers that this package asks for.
var (
	//go:embed prompts/build-recipe.txt
	buildPrompt string
	//go:embed prompts/video.txt
	videoPrompt string
	//go:embed prompts/read-images.txt
	imagesPrompt string
	//go:embed prompts/parse-ingredients.txt
	ingredientsPrompt string
)

const (
	// MaxSourceChars is how much of a text the model gets. A longer text is cut.
	MaxSourceChars = 60000
	// MaxImages is the largest number of pictures in one request.
	MaxImages = 10
	// ingredientChunk is how many ingredient lines go in one request.
	ingredientChunk = 40
)

// text is a string in an answer. A model can give a number or null where
// the schema asks for a string.
type text string

func (t *text) UnmarshalJSON(raw []byte) error {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return err
	}
	switch v := v.(type) {
	case string:
		*t = text(strings.TrimSpace(v))
	case float64:
		*t = text(strconv.FormatFloat(v, 'f', -1, 64))
	case bool:
		*t = text(strconv.FormatBool(v))
	default:
		*t = ""
	}
	return nil
}

// number is a number in an answer. A model can give it as a string.
type number struct{ v *float64 }

func (n *number) UnmarshalJSON(raw []byte) error {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return err
	}
	n.v = nil
	switch v := v.(type) {
	case float64:
		n.v = &v
	case string:
		if f, err := strconv.ParseFloat(strings.Replace(strings.TrimSpace(v), ",", ".", 1), 64); err == nil {
			n.v = &f
		}
	}
	return nil
}

// Line is an ingredient, a step or a note of a recipe that a model made.
type Line struct {
	// Title is the heading of a section, on the first line of the section.
	Title string
	Text  string
}

func (l *Line) UnmarshalJSON(raw []byte) error {
	// A model can give a list of strings where the schema asks for objects.
	var s string
	if json.Unmarshal(raw, &s) == nil {
		*l = Line{Text: strings.TrimSpace(s)}
		return nil
	}
	var v struct {
		Title text `json:"title"`
		Text  text `json:"text"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return err
	}
	*l = Line{Title: string(v.Title), Text: string(v.Text)}
	return nil
}

// Recipe is a recipe as a model wrote it. Every field can be empty.
type Recipe struct {
	Name        string
	Description string
	// Yield is text such as "4 servings" or "12 cookies".
	Yield string
	// The times are ISO 8601 durations such as PT1H30M, or other text
	// such as "overnight".
	TotalTime    string
	PrepTime     string
	PerformTime  string
	Ingredients  []Line
	Instructions []Line
	Notes        []Line
	// Nutrition has schema.org names in camel case, such as proteinContent.
	Nutrition map[string]string
}

// Empty reports whether the model found no recipe in the source.
func (r Recipe) Empty() bool { return len(r.Ingredients) == 0 && len(r.Instructions) == 0 }

type recipeAnswer struct {
	Name         text            `json:"name"`
	Description  text            `json:"description"`
	RecipeYield  text            `json:"recipe_yield"`
	TotalTime    text            `json:"total_time"`
	PrepTime     text            `json:"prep_time"`
	PerformTime  text            `json:"perform_time"`
	Ingredients  []Line          `json:"ingredients"`
	Instructions []Line          `json:"instructions"`
	Notes        []Line          `json:"notes"`
	Nutrition    map[string]text `json:"nutrition"`
}

// nutrients maps the names of the answer to the names that a recipe keeps.
var nutrients = map[string]string{
	"calories": "calories", "carbohydrate_content": "carbohydrateContent", "cholesterol_content": "cholesterolContent",
	"fat_content": "fatContent", "fiber_content": "fiberContent", "protein_content": "proteinContent",
	"saturated_fat_content": "saturatedFatContent", "sodium_content": "sodiumContent", "sugar_content": "sugarContent",
	"trans_fat_content": "transFatContent", "unsaturated_fat_content": "unsaturatedFatContent",
}

func nullable(kind, description string) map[string]any {
	return map[string]any{"type": []string{kind, "null"}, "description": description}
}

func object(required []string, props map[string]any) map[string]any {
	return map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false}
}

func lines(description, title, body string) map[string]any {
	return map[string]any{
		"type": "array", "description": description,
		"items": object([]string{"title", "text"}, map[string]any{
			"title": nullable("string", title),
			"text":  map[string]any{"type": "string", "description": body},
		}),
	}
}

func mustSchema(name string, v map[string]any) schema {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return schema{name: name, json: string(raw)}
}

var recipeSchema = func() schema {
	nutrition := map[string]any{}
	var names []string
	for _, n := range []struct{ name, description string }{
		{"calories", "Calories per serving, as a number without units."},
		{"carbohydrate_content", "Carbohydrates per serving, in grams."},
		{"cholesterol_content", "Cholesterol per serving, in milligrams."},
		{"fat_content", "Total fat per serving, in grams."},
		{"fiber_content", "Fiber per serving, in grams."},
		{"protein_content", "Protein per serving, in grams."},
		{"saturated_fat_content", "Saturated fat per serving, in grams."},
		{"sodium_content", "Sodium per serving, in milligrams."},
		{"sugar_content", "Sugar per serving, in grams."},
		{"trans_fat_content", "Trans fat per serving, in grams."},
		{"unsaturated_fat_content", "Unsaturated fat per serving, in grams."},
	} {
		nutrition[n.name] = nullable("string", n.description)
		names = append(names, n.name)
	}
	nutritionObject := object(names, nutrition)
	nutritionObject["type"] = []string{"object", "null"}
	nutritionObject["description"] = "Nutrition information, only if the source provides it. Do not calculate or estimate it."
	return mustSchema("recipe", object(
		[]string{"name", "description", "recipe_yield", "total_time", "prep_time", "perform_time", "ingredients", "instructions", "notes", "nutrition"},
		map[string]any{
			"name":         map[string]any{"type": "string", "description": "Recipe name or title. Make your best guess if not obvious. Empty if the source has no recipe."},
			"description":  nullable("string", "A brief description of the recipe in a few words or sentences."),
			"recipe_yield": nullable("string", "Recipe yield, e.g., '12 cookies' or '4 servings'."),
			"total_time":   nullable("string", "Total time as an ISO 8601 duration, e.g., 'PT1H30M', or plain text if it isn't a clear duration, e.g., 'overnight'. Use if only one time is available."),
			"prep_time":    nullable("string", "Prep time as an ISO 8601 duration, e.g., 'PT30M', or plain text if it isn't a clear duration. Do not duplicate total_time."),
			"perform_time": nullable("string", "Cook/perform time as an ISO 8601 duration, e.g., 'PT1H', or plain text if it isn't a clear duration. Do not duplicate total_time."),
			"ingredients": lines("List of ingredients in order.",
				"Ingredient section title (e.g., 'Dry Ingredients'). Only set on the first item in each section.",
				"The complete ingredient text, e.g., '1 cup of flour' or '2 cups of onions, chopped'."),
			"instructions": lines("List of instruction steps in order.",
				"Instruction section title. Only set on the first step in each section.",
				"One instruction step. Do not include numeric prefixes like '1.' or 'Step 1', but do include word-based prefixes like 'First' or 'Second'."),
			"notes": lines("List of notes, tips, or variations.",
				"Note title. Ignore generic titles like 'Note' or 'Info' and leave blank.",
				"The note content, such as tips, variations, or preparation advice."),
			"nutrition": nutritionObject,
		}))
}()

var imagesSchema = mustSchema("source", object([]string{"contains_recipe", "content"}, map[string]any{
	"contains_recipe": map[string]any{"type": "boolean", "description": "Whether the source contains a recipe at all. Set to false if there is nothing to transcribe."},
	"content":         map[string]any{"type": "string", "description": "The complete source content, transcribed as markdown. Include everything: the title, yield, times, every ingredient (with any section headings), every instruction step in order, notes, tips, storage advice, equipment, nutrition information, and attribution. Transcribe, do not summarize, and do not translate."},
}))

var ingredientsSchema = mustSchema("ingredients", object([]string{"ingredients"}, map[string]any{
	"ingredients": map[string]any{
		"type": "array", "description": "One parsed ingredient for each input ingredient, in the same order.",
		"items": object([]string{"quantity", "unit", "food", "note"}, map[string]any{
			"quantity": nullable("number", "The amount, e.g., 1.5. Null if the ingredient has no amount."),
			"unit":     nullable("string", "The unit of measure, e.g., 'cup'. Null if the ingredient has no unit."),
			"food":     nullable("string", "The food, e.g., 'onion'. Null if uncertain."),
			"note":     nullable("string", "Everything else, e.g., 'chopped'."),
		}),
	},
}))

// cut keeps at most max characters of s.
func cut(s string, max int) string {
	n := 0
	for i := range s {
		if n == max {
			return s[:i]
		}
		n++
	}
	return s
}

// BuildRecipe makes a recipe from text: the text of a page or a document,
// or what ReadImages gave. With video, the text is the caption and the
// transcript of a video. The recipe is Empty when the text has no recipe.
func (c *Client) BuildRecipe(ctx context.Context, source string, video bool) (Recipe, error) {
	if !c.CanText() {
		return Recipe{}, ErrOff
	}
	prompt := buildPrompt
	if video {
		prompt += videoPrompt
	}
	var answer recipeAnswer
	if err := c.ask(ctx, c.cfg.Text, prompt, cut(source, MaxSourceChars), nil, recipeSchema, &answer); err != nil {
		return Recipe{}, err
	}
	r := Recipe{
		Name: string(answer.Name), Description: string(answer.Description), Yield: string(answer.RecipeYield),
		TotalTime: string(answer.TotalTime), PrepTime: string(answer.PrepTime), PerformTime: string(answer.PerformTime),
		Nutrition: map[string]string{},
	}
	keep := func(list []Line) []Line {
		out := []Line{}
		for _, l := range list {
			if l.Text != "" {
				out = append(out, l)
			}
		}
		return out
	}
	r.Ingredients, r.Instructions, r.Notes = keep(answer.Ingredients), keep(answer.Instructions), keep(answer.Notes)
	for name, value := range answer.Nutrition {
		if key, ok := nutrients[name]; ok && value != "" {
			r.Nutrition[key] = string(value)
		}
	}
	return r, nil
}

// ReadImages writes down the text of the pictures, which are the pages of
// one recipe in their order. found is false when the pictures show no recipe.
func (c *Client) ReadImages(ctx context.Context, images []Image) (content string, found bool, err error) {
	if !c.CanImages() {
		return "", false, ErrOff
	}
	if len(images) == 0 || len(images) > MaxImages {
		return "", false, fmt.Errorf("ai: %d images", len(images))
	}
	var answer struct {
		ContainsRecipe *bool `json:"contains_recipe"`
		Content        text  `json:"content"`
	}
	user := "The source is the attached image."
	if len(images) > 1 {
		user = fmt.Sprintf("The source is the %d attached images, in order.", len(images))
	}
	if err := c.ask(ctx, c.cfg.Image, imagesPrompt, user, images, imagesSchema, &answer); err != nil {
		return "", false, err
	}
	if answer.Content == "" || (answer.ContainsRecipe != nil && !*answer.ContainsRecipe) {
		return "", false, nil
	}
	return string(answer.Content), true, nil
}

// Ingredient is an ingredient line that a model read into its parts.
type Ingredient struct {
	Quantity *float64
	Unit     string
	Food     string
	Note     string
}

// ParseIngredients reads each ingredient line into its parts. The answer
// has one item for each line, in the same order.
func (c *Client) ParseIngredients(ctx context.Context, input []string) ([]Ingredient, error) {
	if !c.CanText() {
		return nil, ErrOff
	}
	out := make([]Ingredient, 0, len(input))
	for start := 0; start < len(input); start += ingredientChunk {
		chunk := input[start:min(start+ingredientChunk, len(input))]
		var list strings.Builder
		for i, line := range chunk {
			fmt.Fprintf(&list, "%d. %s\n", i+1, strings.Join(strings.Fields(line), " "))
		}
		var answer struct {
			Ingredients []struct {
				Quantity number `json:"quantity"`
				Unit     text   `json:"unit"`
				Food     text   `json:"food"`
				Note     text   `json:"note"`
			} `json:"ingredients"`
		}
		if err := c.ask(ctx, c.cfg.Text, ingredientsPrompt, list.String(), nil, ingredientsSchema, &answer); err != nil {
			return nil, err
		}
		if len(answer.Ingredients) != len(chunk) {
			return nil, fmt.Errorf("%w: %d ingredients for %d lines", ErrBadAnswer, len(answer.Ingredients), len(chunk))
		}
		for _, a := range answer.Ingredients {
			item := Ingredient{Unit: string(a.Unit), Food: string(a.Food), Note: string(a.Note)}
			if q := a.Quantity.v; q != nil && *q > 0 {
				item.Quantity = q
			}
			out = append(out, item)
		}
	}
	return out, nil
}
