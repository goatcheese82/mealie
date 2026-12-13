package ingredient

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// Parsed is what the reader found in one ingredient line.
type Parsed struct {
	// Quantity is nil when the line has no quantity.
	Quantity *float64
	// Unit is the name of the unit: the name that the group gives it, or
	// the English name of a common unit. It is empty when the line has no unit.
	Unit string
	// UnitText is the unit as the line writes it.
	UnitText string
	// Food is the name of the food as the line writes it.
	Food string
	// Note is the rest: how to prepare the food, sizes and alternatives.
	Note string
}

var (
	// timesRe is the sign in "2 x 400 g".
	timesRe = regexp.MustCompile(`^[x×]\s*`)
	// leadOfRe is the start of "juice of 1 lemon".
	leadOfRe = regexp.MustCompile(`^(\pL[\pL ]{0,30}?) of (\d)`)
	// splitRe is where the name of the food ends and the note starts.
	splitRe = regexp.MustCompile(`[,;]| [-–—] `)
	// tailRe is a phrase at the end of the name that belongs in the note.
	tailRe = regexp.MustCompile(`(?i)\s+((?:or (?:more )?)?to taste|as needed|if needed|if desired|if you like|optional|divided|to serve|to garnish|for (?:serving|garnish|garnishing|dusting|frying|greasing|brushing|drizzling|sprinkling|topping|decoration|decorating|the pan)|plus (?:more|extra)\b.*)$`)
)

// maxTails is the largest number of phrases that the reader moves from
// the end of a name to the note.
const maxTails = 4

// unitStart looks for a unit at the start of the words, with or without a
// size word such as "heaping" before it. Something must follow the unit:
// in "2 cloves" the word is the food.
func (l *Lexicon) unitStart(words []string) (size, name string, n int) {
	if len(words) >= 2 && sizeWords[fold(words[0])] {
		if name, n := l.unitAt(words[1:]); n > 0 && len(words) > n+1 {
			return words[0], name, n + 1
		}
	}
	if name, n := l.unitAt(words); n > 0 && len(words) > n {
		return "", name, n
	}
	return "", "", 0
}

// measure reads a quantity and a unit at the start of s, as in "400g
// tins". text is the two as the line writes them.
func (l *Lexicon) measure(s string) (text string, rest []string, ok bool) {
	_, _, after, found := quantity(s)
	if !found {
		return "", nil, false
	}
	words := strings.Fields(after)
	_, n := l.unitAt(words)
	if n == 0 {
		return "", nil, false
	}
	text = strings.TrimSpace(s[:len(s)-len(after)])
	if !strings.HasPrefix(after, " ") {
		// "400g" and "14-ounce" have no space.
		text += words[0]
		return text + pad(strings.Join(words[1:n], " ")), words[n:], true
	}
	return text + pad(strings.Join(words[:n], " ")), words[n:], true
}

func pad(s string) string {
	if s == "" {
		return ""
	}
	return " " + s
}

// Parse reads one ingredient line. lex can be nil.
func Parse(line string, lex *Lexicon) Parsed {
	if lex == nil {
		lex = NewLexicon(nil)
	}
	s := clean(line)
	if s == "" {
		return Parsed{}
	}
	s, parens := splitParens(s)
	var p Parsed

	// "juice of 1 lemon" is 1 lemon with the note "juice".
	lead := ""
	if m := leadOfRe.FindStringSubmatch(s); m != nil {
		if _, n := lex.unitAt(strings.Fields(m[1])); n == 0 {
			lead = m[1]
			s = s[len(m[0])-len(m[2]):]
		}
	}

	rangeText, rest := p.readQuantity(s, lex)

	// "2 x 400 g tins" and "1 28 oz can": the second measure is a size.
	innerSize := ""
	if p.Quantity != nil {
		inner := rest
		times := timesRe.FindString(inner)
		inner = inner[len(times):]
		if text, after, ok := lex.measure(inner); ok {
			if _, _, n := lex.unitStart(after); times != "" || n > 0 {
				innerSize, rest = text, strings.Join(after, " ")
			}
		}
	}

	words := strings.Fields(rest)
	size := ""
	if sz, name, n := lex.unitStart(words); n > 0 {
		unitWords := words[:n]
		if sz != "" {
			unitWords = unitWords[1:]
		}
		text := strings.Join(unitWords, " ")
		// Without a quantity, a short word is a unit only before "of".
		if p.Quantity != nil || strings.EqualFold(words[n], "of") || utf8.RuneCountInString(fold(text)) > 2 {
			p.Unit, p.UnitText, size = name, strings.TrimSuffix(text, "."), sz
			words = words[n:]
			if len(words) > 1 && strings.EqualFold(words[0], "of") {
				words = words[1:]
			}
		}
	}

	// "1 cup plus 2 tablespoons flour".
	plus := ""
	if p.Unit != "" && len(words) >= 3 && (strings.EqualFold(words[0], "plus") || words[0] == "+") {
		if text, after, ok := lex.measure(strings.Join(words[1:], " ")); ok && len(after) > 0 {
			plus, words = words[0]+" "+text, after
			if len(words) > 1 && strings.EqualFold(words[0], "of") {
				words = words[1:]
			}
		}
	}

	food, note := strings.Join(words, " "), ""
	if loc := splitRe.FindStringIndex(food); loc != nil {
		food, note = food[:loc[0]], food[loc[1]:]
	}
	var tails []string
	for len(tails) < maxTails {
		m := tailRe.FindStringSubmatchIndex(food)
		if m == nil {
			break
		}
		tails = append([]string{food[m[2]:m[3]]}, tails...)
		food = food[:m[0]]
	}
	food = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(food), "*"))
	if note == "" && len(tails) == 0 {
		food = strings.TrimSuffix(food, ".")
	}
	if food == "" && note != "" {
		// ", chopped" has no name: keep the text as the name.
		food, note = strings.TrimSpace(note), ""
	}
	p.Food = food

	if rangeText != "" && p.UnitText != "" {
		rangeText += " " + p.UnitText
	}
	parts := append([]string{size, rangeText, innerSize, lead}, parens...)
	parts = append(parts, plus, note)
	p.Note = joinNotes(append(parts, tails...)...)
	return p
}

// readQuantity reads the quantity at the start of s into p. It returns the
// text of a range, and the text after the quantity.
func (p *Parsed) readQuantity(s string, lex *Lexicon) (rangeText, rest string) {
	if v, rangeText, rest, ok := quantity(s); ok {
		p.Quantity = &v
		return rangeText, strings.TrimSpace(rest)
	}
	first, after, _ := strings.Cut(s, " ")
	words := strings.Fields(after)
	if len(words) == 0 {
		return "", s
	}
	word := strings.ToLower(first)
	_, _, unitWords := lex.unitStart(words)
	switch v, isNumber := numberWords[word]; {
	case word == "half":
		// "half a lemon" and "half cup", but not "half and half".
		skipped := 0
		for skipped < len(words)-1 && isArticle(words[skipped]) {
			skipped++
		}
		if skipped == 0 && unitWords == 0 {
			return "", s
		}
		p.Quantity = &v
		return "", strings.Join(words[skipped:], " ")
	case isNumber:
		p.Quantity = &v
		return "", after
	case (word == "a" || word == "an") && (unitWords > 0 || !vagueWords[strings.ToLower(words[0])]):
		// "a pinch of salt" is 1 pinch and "a ripe banana" is 1 banana,
		// but "a few leaves" and "a little oil" have no quantity.
		one := 1.0
		p.Quantity = &one
		return "", after
	}
	return "", s
}

// vagueWords after "a" make a quantity that is not a number.
var vagueWords = set("few", "little", "bit", "couple", "lot", "touch", "bunch", "number", "variety", "mix", "mixture", "selection")

func isArticle(word string) bool {
	switch strings.ToLower(word) {
	case "a", "an", "of":
		return true
	}
	return false
}
