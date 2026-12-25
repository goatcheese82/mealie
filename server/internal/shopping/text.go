package shopping

import (
	"math"
	"strconv"
	"strings"
)

// The rules of this file are the rules of web/src/lib/shopping/items.ts and
// web/src/lib/recipes/ingredient-text.ts, and of models.py of the Home
// Assistant integration. Change them together.

// glyphs are the fractions that have one character.
var glyphs = map[[2]int]string{
	{1, 2}: "½", {1, 3}: "⅓", {2, 3}: "⅔", {1, 4}: "¼", {3, 4}: "¾",
	{1, 5}: "⅕", {2, 5}: "⅖", {3, 5}: "⅗", {4, 5}: "⅘", {1, 6}: "⅙", {5, 6}: "⅚",
	{1, 8}: "⅛", {3, 8}: "⅜", {5, 8}: "⅝", {7, 8}: "⅞",
}

const (
	// maxDenominator is the largest denominator a quantity is shown with.
	maxDenominator = 10
	// precision is how many digits a decimal quantity is shown with.
	precision = 3
)

// FormatQuantity writes a quantity as the web app does: "1 ½" when
// fraction is true, and "1.5" when it is false. Zero is "".
func FormatQuantity(quantity float64, fraction bool) string {
	if !(quantity > 0) {
		return ""
	}
	if !fraction {
		low := math.Pow10(-precision)
		if quantity < low {
			return "< " + strconv.FormatFloat(low, 'f', -1, 64)
		}
		// Three digits that count, and no zeros at the end.
		rounded, _ := strconv.ParseFloat(strconv.FormatFloat(quantity, 'e', precision-1, 64), 64)
		return strconv.FormatFloat(rounded, 'f', -1, 64)
	}
	if quantity < 1.0/maxDenominator {
		return "< 1/" + strconv.Itoa(maxDenominator)
	}
	whole := math.Floor(quantity)
	rest := quantity - whole
	n, d, bestError := 0, 1, rest
	for den := 1; den <= maxDenominator; den++ {
		num := int(math.Floor(rest*float64(den) + 0.5))
		if e := math.Abs(rest - float64(num)/float64(den)); e < bestError-1e-9 {
			n, d, bestError = num, den, e
		}
	}
	if n == d {
		whole, n, d = whole+1, 0, 1
	}
	var parts []string
	if whole > 0 {
		parts = append(parts, strconv.FormatFloat(whole, 'f', 0, 64))
	}
	if n > 0 {
		if glyph, ok := glyphs[[2]int{n, d}]; ok {
			parts = append(parts, glyph)
		} else {
			parts = append(parts, strconv.Itoa(n)+"/"+strconv.Itoa(d))
		}
	}
	return strings.Join(parts, " ")
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// Text gives the item as one text, as the web app shows it: "2 cups milk,
// whole". An item without a food has its note as the name: "2 paper
// towels". The unit is plural for amounts above one. The food is plural
// for amounts above one that have no unit: "3 onions", but "2 cups onion".
func (it Item) Text() string {
	has := it.Quantity > 0
	fraction := true
	if it.Unit != nil {
		fraction = it.Unit.Fraction
	}
	var parts []string
	if q := FormatQuantity(it.Quantity, fraction); q != "" {
		parts = append(parts, q)
	}
	if u := it.Unit; u != nil && has {
		plural := it.Quantity > 1
		name := ""
		if u.UseAbbreviation {
			name = u.Abbreviation
			if plural {
				name = or(u.PluralAbbreviation, u.Abbreviation)
			}
		}
		if name == "" {
			name = u.Name
			if plural {
				name = or(u.PluralName, u.Name)
			}
		}
		if name != "" {
			parts = append(parts, name)
		}
	}
	note := strings.TrimSpace(it.Note)
	if it.Food == nil {
		// Without a food, the note is the name.
		if note != "" {
			parts = append(parts, note)
		}
		return strings.Join(parts, " ")
	}
	name := it.Food.Name
	if !(has && it.Quantity <= 1) && !(has && it.Unit != nil) {
		name = or(it.Food.PluralName, it.Food.Name)
	}
	if name != "" {
		parts = append(parts, name)
	}
	main := strings.Join(parts, " ")
	if main != "" && note != "" {
		return main + ", " + note
	}
	return or(main, note)
}
