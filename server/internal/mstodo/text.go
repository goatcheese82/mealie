package mstodo

import (
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/ingredient"
	"github.com/goatcheese82/mealie/server/internal/shopping"
)

// The rules of this file for a text that becomes an item are the rules of
// shopping_item_body in models.py of the Home Assistant integration.
// Change them together.

// maxTitle is the longest title that Microsoft To Do takes for a task.
const maxTitle = 255

// plain is a text with one space between its words.
func plain(text string) string { return strings.Join(strings.Fields(text), " ") }

// same reports whether two texts are the same. Spaces make no difference.
func same(a, b string) bool { return plain(a) == plain(b) }

// short is the text of an item as the title of a task.
func short(text string) string {
	text = plain(text)
	if r := []rune(text); len(r) > maxTitle {
		return string(r[:maxTitle-1]) + "…"
	}
	return text
}

var (
	wordRe   = regexp.MustCompile(`\p{L}+`)
	numberRe = regexp.MustCompile(`\p{Nd}+`)
	// smallWords have no meaning for a shopping list, and numberWords are a quantity.
	smallWords  = []string{"a", "an", "of", "the"}
	numberWords = []string{
		"one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve",
		"half", "quarter", "third",
	}
)

// formOf reports whether two words are the same word, also for a plural:
// "lb" and "lbs".
func formOf(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	return b == a || b == a+"s" || (len(a) > 3 && strings.HasPrefix(b, a))
}

// hasAllWords reports whether the parts of a line have each word of the
// text. The reader can lose a word: it reads "2 dozen eggs" as 2 eggs.
func hasAllWords(line ingredient.Line, text string) bool {
	parts := []string{line.UnitText, line.FoodText, line.Note}
	if u := line.Unit; u != nil {
		parts = append(parts, u.Name, u.PluralName, u.Abbreviation, u.PluralAbbreviation)
	}
	kept := strings.ToLower(strings.Join(parts, " "))
	hasQuantity := line.Quantity != nil && *line.Quantity != 0
	if !hasQuantity {
		known := numberRe.FindAllString(kept, -1)
		for _, n := range numberRe.FindAllString(text, -1) {
			if !slices.Contains(known, n) {
				return false
			}
		}
	}
	known := wordRe.FindAllString(kept, -1)
	for _, word := range wordRe.FindAllString(strings.ToLower(text), -1) {
		if slices.Contains(smallWords, word) || (hasQuantity && slices.Contains(numberWords, word)) {
			continue
		}
		if !slices.ContainsFunc(known, func(k string) bool { return formOf(word, k) }) {
			return false
		}
	}
	return true
}

// itemFor returns the item for a text that the reader read into its
// parts. The text stays as it is when the reader found nothing in it, and
// when the parts do not have all of its words. A unit that the group does
// not have, or a food that it does not have, goes to the note.
func itemFor(line ingredient.Line, text string) shopping.ItemInput {
	text = strings.TrimSpace(text)
	var quantity float64
	if line.Quantity != nil {
		quantity = *line.Quantity
	}
	if (quantity == 0 && line.Unit == nil && line.Food == nil) || quantity < 0 || quantity > shopping.MaxQuantity || !hasAllWords(line, text) {
		return shopping.ItemInput{Note: clip(text)}
	}
	var lead []string
	if line.Unit == nil && line.UnitText != "" {
		lead = append(lead, line.UnitText)
	}
	if line.Food == nil && line.FoodText != "" {
		lead = append(lead, line.FoodText)
	}
	var notes []string
	if len(lead) > 0 {
		notes = append(notes, strings.Join(lead, " "))
	}
	if line.Note != "" {
		notes = append(notes, line.Note)
	}
	in := shopping.ItemInput{Quantity: quantity, Note: strings.Join(notes, ", ")}
	if line.Unit != nil {
		in.UnitID = &line.Unit.ID
	}
	if line.Food != nil {
		in.FoodID = &line.Food.ID
	} else if in.Note == "" {
		in.Note = text
	}
	in.Note = clip(in.Note)
	return in
}

// clip makes a note as long as an item can have it.
func clip(note string) string {
	if r := []rune(note); len(r) > shopping.MaxNote {
		return strings.TrimSpace(string(r[:shopping.MaxNote]))
	}
	return note
}

func sameID(id *uuid.UUID, other uuid.UUID, has bool) bool {
	if id == nil {
		return !has
	}
	return has && *id == other
}

// isItem reports whether an item is for the same thing and the same
// amount as in.
func isItem(it shopping.Item, in shopping.ItemInput) bool {
	var unitID, foodID uuid.UUID
	if it.Unit != nil {
		unitID = it.Unit.ID
	}
	if it.Food != nil {
		foodID = it.Food.ID
	}
	return sameID(in.UnitID, unitID, it.Unit != nil) && sameID(in.FoodID, foodID, it.Food != nil) &&
		math.Abs(it.Quantity-in.Quantity) <= 1e-3 &&
		foldText(it.Note) == foldText(in.Note)
}

// foldText is a text for a comparison without capital letters.
func foldText(text string) string {
	return strings.Map(unicode.ToLower, plain(text))
}
