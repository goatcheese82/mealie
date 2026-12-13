// Package scrape makes recipes from web pages.
//
// Parse reads a page and gives a Draft. It does no network or database
// work. Service fetches the page, saves the recipe and downloads its image.
// The reading of the page is the work of github.com/patonus-labs/recipe, a
// Go port of recipe-scrapers.
package scrape

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/patonus-labs/recipe"

	"github.com/goatcheese82/mealie/server/internal/recipes"
)

// ErrNoRecipe means the page has no recipe and no title to start one from.
var ErrNoRecipe = errors.New("scrape: no recipe found")

// The limits of a saved recipe. They are the limits of the recipe API, so
// that an imported recipe can always be edited and saved again.
const (
	maxName        = 256
	maxDescription = 10000
	maxLine        = 2048
	maxHeading     = 256
	maxText        = 20000
	maxYieldText   = 128
	maxAmount      = 64
	maxURL         = 2048
	maxIngredients = 500
	maxSteps       = 500
	maxNotes       = 100
	maxOrganizers  = 30
	maxOrganizer   = 128
)

// Draft is a recipe as a page gives it, before it is saved.
type Draft struct {
	// Recipe has no tags, categories or tools: the names below are not ids yet.
	Recipe recipes.Input
	// ImageURL is the address of the recipe's picture, or empty.
	ImageURL   string
	Tags       []string
	Categories []string
	Tools      []string
	// Stub is true when the page gave a name but no ingredients and no steps.
	Stub bool
}

// nutrients are the nutrition fields that a recipe keeps.
var nutrients = []string{
	"calories", "carbohydrateContent", "cholesterolContent", "fatContent", "fiberContent", "proteinContent",
	"saturatedFatContent", "sodiumContent", "sugarContent", "transFatContent", "unsaturatedFatContent",
}

// Parse reads the recipe from a page in UTF-8. sourceURL is the address of
// the page, or empty when the page was pasted. The address selects the
// reader for that site, and relative links are resolved against it.
func Parse(page []byte, sourceURL string) (d Draft, err error) {
	// The reader is young code that gets pages from anywhere. A page that
	// makes it panic must not take the server down.
	defer func() {
		if r := recover(); r != nil {
			d, err = Draft{}, fmt.Errorf("scrape: the page reader failed: %v", r)
		}
	}()
	r, err := recipe.Scrape(page, sourceURL, recipe.WithSupportedOnly(false), recipe.WithSimpleOpenGraph())
	if errors.Is(err, recipe.ErrInvalidURL) && sourceURL != "" {
		r, err = recipe.Scrape(page, "", recipe.WithSupportedOnly(false), recipe.WithSimpleOpenGraph())
	}
	if errors.Is(err, recipe.ErrNotFound) || (err == nil && r == nil) {
		return Draft{}, ErrNoRecipe
	}
	if err != nil {
		return Draft{}, fmt.Errorf("scrape: %w", err)
	}
	return draftOf(r, sourceURL), nil
}

func draftOf(r *recipe.Recipe, sourceURL string) Draft {
	in := recipes.Input{
		Name:        limit(clean(r.Title), maxName),
		Description: limit(strings.TrimSpace(r.Description), maxDescription),
		PrepSeconds: seconds(r.PrepTime), PerformSeconds: seconds(r.CookTime), TotalSeconds: seconds(r.TotalTime),
		Nutrition: map[string]string{},
	}
	if in.Name == "" {
		in.Name = "Untitled recipe"
		if u, err := url.Parse(sourceURL); err == nil && u.Hostname() != "" {
			in.Name = "Recipe from " + strings.TrimPrefix(u.Hostname(), "www.")
		}
	}
	if len(sourceURL) <= maxURL {
		in.SourceURL = sourceURL
	}
	in.Servings, in.YieldQuantity, in.YieldText = parseYield(r.Yields)
	for _, key := range nutrients {
		if v := clean(r.Nutrients[key]); v != "" {
			in.Nutrition[key] = limit(v, maxAmount)
		}
	}
	in.Ingredients = ingredients(r)
	in.Instructions, in.Notes = steps(r)
	for _, n := range r.Notes {
		if n = strings.TrimSpace(n); n != "" && len(in.Notes) < maxNotes {
			in.Notes = append(in.Notes, recipes.NoteInput{Text: limit(n, maxText)})
		}
	}
	return Draft{
		Recipe:     in,
		ImageURL:   absolute(r.Image, sourceURL),
		Tags:       names(r.Keywords),
		Categories: names(r.Categories),
		Tools:      names(r.Equipment),
		Stub:       len(in.Ingredients) == 0 && len(in.Instructions) == 0,
	}
}

// ingredients gives one line for each ingredient. The text of the page is
// the note and the original text of the line: nothing has split it into a
// quantity, a unit and a food yet. A group name is the title of the first
// line of the group.
func ingredients(r *recipe.Recipe) []recipes.IngredientInput {
	groups := r.IngredientGroups
	named := false
	for _, g := range groups {
		named = named || clean(g.Purpose) != ""
	}
	if !named {
		groups = []recipe.IngredientGroup{{Ingredients: r.Ingredients}}
	}
	out := []recipes.IngredientInput{}
	for _, g := range groups {
		title := limit(clean(g.Purpose), maxHeading)
		for _, line := range g.Ingredients {
			if line = limit(clean(line), maxLine); line == "" || len(out) >= maxIngredients {
				continue
			}
			out = append(out, recipes.IngredientInput{Title: title, Note: line, OriginalText: line})
			title = ""
		}
	}
	return out
}

// steps gives the steps of the recipe. A section name is the title of the
// first step of the section. A tip between the steps becomes a note.
func steps(r *recipe.Recipe) ([]recipes.InstructionInput, []recipes.NoteInput) {
	out, notes := []recipes.InstructionInput{}, []recipes.NoteInput{}
	section := ""
	for _, st := range r.InstructionsStructured {
		text, name := limit(strings.TrimSpace(st.Text), maxText), limit(clean(st.Name), maxHeading)
		if text == "" {
			text, name = name, ""
		}
		if text == "" {
			continue
		}
		if st.Kind == recipe.InstructionKindTip {
			if len(notes) < maxNotes {
				notes = append(notes, recipes.NoteInput{Title: name, Text: text})
			}
			continue
		}
		if len(out) >= maxSteps {
			continue
		}
		step := recipes.InstructionInput{Text: text}
		if name != text {
			step.Summary = name
		}
		if s := limit(clean(st.Section), maxHeading); s != section {
			step.Title, section = s, s
		}
		out = append(out, step)
	}
	if len(out) > 0 {
		return out, notes
	}
	for _, text := range r.Instructions {
		if text = limit(strings.TrimSpace(text), maxText); text != "" && len(out) < maxSteps {
			out = append(out, recipes.InstructionInput{Text: text})
		}
	}
	return out, notes
}

func seconds(d time.Duration) *int32 {
	s := int64(d / time.Second)
	if s <= 0 || s > 1<<31-1 {
		return nil
	}
	n := int32(s)
	return &n
}

// clean makes one line of the text, with single spaces.
func clean(s string) string { return strings.Join(strings.Fields(s), " ") }

// limit cuts the text to at most n characters.
func limit(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return strings.TrimSpace(string([]rune(s)[:n]))
}

var (
	yieldLead   = regexp.MustCompile(`(?i)^(?:makes|serves|yields?|servings?|portions?)\s*:?\s*`)
	yieldNumber = regexp.MustCompile(`^(\d+(?:[.,]\d+)?)(?:\s*(?:-|–|to)\s*\d+(?:[.,]\d+)?)?\s*(.*)$`)
)

// servingWords are the words after a number that mean servings, in the
// languages of the sites that people import most.
var servingWords = map[string]bool{
	"": true, "serving": true, "servings": true, "serving(s)": true, "portion": true, "portions": true,
	"person": true, "persons": true, "people": true, "item": true, "items": true,
	"portionen": true, "personen": true, "porciones": true, "raciones": true, "personas": true,
	"personnes": true, "porzioni": true, "persone": true, "porties": true, "portioner": true, "porcji": true, "porcje": true,
}

// parseYield reads a yield such as "4 servings" or "24 cookies". It gives
// the servings, or the yield quantity and its text. A range such as "6-8
// servings" gives its first number. Text without a number stays text.
func parseYield(text string) (servings, quantity float64, rest string) {
	text = clean(text)
	body := yieldLead.ReplaceAllString(text, "")
	m := yieldNumber.FindStringSubmatch(body)
	if m == nil {
		return 0, 0, limit(text, maxYieldText)
	}
	n, err := strconv.ParseFloat(strings.Replace(m[1], ",", ".", 1), 64)
	if err != nil || n <= 0 {
		return 0, 0, limit(text, maxYieldText)
	}
	word := strings.Trim(strings.ToLower(m[2]), " .,;:")
	if servingWords[word] {
		return n, 0, ""
	}
	return 0, n, limit(strings.TrimSpace(m[2]), maxYieldText)
}

// names cleans a list of tag, category or tool names: one line each, no
// name twice, and a name in lower case gets capital letters.
func names(list []string) []string {
	out, seen := []string{}, map[string]bool{}
	for _, n := range list {
		n = clean(n)
		key := strings.ToLower(n)
		if n == "" || utf8.RuneCountInString(n) > maxOrganizer || seen[key] || len(out) >= maxOrganizers {
			continue
		}
		seen[key] = true
		if n == key {
			n = titleCase(n)
		}
		out = append(out, n)
	}
	return out
}

func titleCase(s string) string {
	start := true
	return strings.Map(func(r rune) rune {
		if start && unicode.IsLetter(r) {
			start = false
			return unicode.ToUpper(r)
		}
		start = r == ' ' || r == '-'
		return r
	}, s)
}

// absolute resolves ref against base and returns it when it is an http
// or https address.
func absolute(ref, base string) string {
	u, err := url.Parse(strings.TrimSpace(ref))
	if err != nil || ref == "" {
		return ""
	}
	if b, err := url.Parse(base); err == nil && b.IsAbs() {
		u = b.ResolveReference(u)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(u.String()) > maxURL {
		return ""
	}
	return u.String()
}

// Page returns a page for pasted text. Text that is JSON is taken as
// schema.org recipe data and put in a page. Other text is HTML already.
func Page(data string) []byte {
	data = strings.TrimSpace(data)
	if (strings.HasPrefix(data, "{") || strings.HasPrefix(data, "[")) && json.Valid([]byte(data)) {
		// "</" cannot end the script element when it is written as "<\/",
		// which is the same text in JSON.
		safe := strings.ReplaceAll(data, "</", `<\/`)
		return []byte(`<!DOCTYPE html><html><head><script type="application/ld+json">` + safe + `</script></head><body></body></html>`)
	}
	return []byte(data)
}

var (
	urlInText = regexp.MustCompile(`(?i)\bhttps?://[^\s<>"']+`)
	wwwInText = regexp.MustCompile(`(?i)\bwww\.[^\s<>"']+`)
	bareHost  = regexp.MustCompile(`(?i)^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+(/\S*)?$`)
)

// ErrBadURL means the text has no web address in it.
var ErrBadURL = errors.New("scrape: no web address")

// FindURL returns the first web address in the text. A phone shares a
// recipe as "Title - https://site/recipe", so the address can be anywhere
// in the text. An address without a scheme gets https.
func FindURL(text string) (string, error) {
	text = strings.TrimSpace(text)
	found := urlInText.FindString(text)
	if found == "" {
		if w := wwwInText.FindString(text); w != "" {
			found = "https://" + w
		} else if bareHost.MatchString(text) {
			found = "https://" + text
		}
	}
	// A sentence can end right after the address.
	found = strings.TrimRight(found, ".,;:!?)]}")
	u, err := url.Parse(found)
	if err != nil || found == "" || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || len(found) > maxURL {
		return "", ErrBadURL
	}
	u.Scheme = strings.ToLower(u.Scheme)
	return u.String(), nil
}
