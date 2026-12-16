package ingredient

import (
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/goatcheese82/mealie/server/internal/catalog"
	"github.com/goatcheese82/mealie/server/internal/recipes"
)

// UnitEntry is a unit of the group with all its spellings.
type UnitEntry struct {
	recipes.Unit
	Aliases []string
}

// FoodEntry is a food of the group with all its names.
type FoodEntry struct {
	recipes.Food
	Aliases []string
}

// Line is an ingredient line after the reader compared it with the units
// and the foods of a group.
type Line struct {
	// Input is the line as the caller gave it.
	Input    string
	Quantity *float64
	// Unit is the unit of the group, or nil when the line has no unit or
	// the group does not have it.
	Unit *recipes.Unit
	// UnitText is the unit as the line writes it, and UnitName is a good
	// name for it. Both are empty when the line has no unit.
	UnitText string
	UnitName string
	// UnitPlural is the plural of UnitName when the reader knows it.
	UnitPlural string
	// Food is the food of the group, or nil when the group does not have it.
	Food *recipes.Food
	// FoodText is the name of the food as the line writes it.
	FoodText string
	Note     string
	// Confidence is how sure the NLP reader is of the parts. It is nil
	// for the other readers.
	Confidence *Confidence
	// Substitutions are the alternatives that the NLP reader found in
	// the line, as the broth in "stock or broth".
	Substitutions []catalog.Substitution
}

// Index holds the units and the foods of one group for the reader.
type Index struct {
	lex      *Lexicon
	unitList []recipes.Unit
	units    map[string]*recipes.Unit
	foods    map[string]*recipes.Food
	// tight has the names of the foods without spaces, so "corn starch"
	// finds "cornstarch".
	tight map[string]*recipes.Food
	// byWords has the names of the foods by their number of words.
	byWords map[int][]string
}

// NewIndex makes an Index. When two items have the same spelling, a name
// wins over a plural name, and a plural name wins over an alias. Between
// two of the same kind, the first in the list wins.
func NewIndex(units []UnitEntry, foods []FoodEntry) *Index {
	x := &Index{
		units: map[string]*recipes.Unit{}, foods: map[string]*recipes.Food{},
		tight: map[string]*recipes.Food{}, byWords: map[int][]string{},
	}
	for _, u := range units {
		x.unitList = append(x.unitList, u.Unit)
	}
	spellings := map[string]string{}
	addUnit := func(u *recipes.Unit, spelling string) {
		if key := fold(spelling); key != "" && x.units[key] == nil {
			x.units[key] = u
			spellings[key] = u.Name
		}
	}
	for i := range units {
		addUnit(&units[i].Unit, units[i].Name)
	}
	for i := range units {
		u := &units[i]
		addUnit(&u.Unit, u.PluralName)
		addUnit(&u.Unit, u.Abbreviation)
		addUnit(&u.Unit, u.PluralAbbreviation)
	}
	for i := range units {
		for _, a := range units[i].Aliases {
			addUnit(&units[i].Unit, a)
		}
	}
	x.lex = NewLexicon(spellings)

	addFood := func(f *recipes.Food, name string) {
		key := fold(name)
		if key == "" || x.foods[key] != nil {
			return
		}
		x.foods[key] = f
		n := strings.Count(key, " ") + 1
		x.byWords[n] = append(x.byWords[n], key)
		if t := strings.ReplaceAll(key, " ", ""); x.tight[t] == nil {
			x.tight[t] = f
		}
	}
	for i := range foods {
		addFood(&foods[i].Food, foods[i].Name)
	}
	for i := range foods {
		addFood(&foods[i].Food, foods[i].PluralName)
	}
	for i := range foods {
		for _, a := range foods[i].Aliases {
			addFood(&foods[i].Food, a)
		}
	}
	for _, keys := range x.byWords {
		sort.Strings(keys)
	}
	return x
}

// descriptors are words that say how a food is, not what it is. The
// reader moves them to the note, but only when the rest of the name is a
// food of the group: "large eggs" is the food "egg" with the note "large".
// A word that makes another food, as in "coconut milk", is not in the list.
var descriptors = set(
	// Size.
	"large", "small", "medium", "big", "extra", "jumbo",
	// State.
	"fresh", "dried", "frozen", "canned", "cooked", "uncooked", "raw", "ripe", "boneless",
	"skinless", "unsalted", "salted", "organic", "warm", "cold", "lukewarm", "softened", "melted", "chilled",
	"plain", "lean", "good", "quality",
	// How it is cut or prepared.
	"chopped", "diced", "minced", "sliced", "grated", "shredded", "peeled", "crushed", "ground", "beaten",
	"toasted", "roasted", "cubed", "halved", "quartered", "trimmed", "rinsed", "drained", "packed", "sifted",
	"crumbled", "mashed", "pitted", "seeded", "deveined", "zested", "juiced", "cracked", "smashed", "torn",
	"thawed", "divided",
	// How much it is cut or prepared.
	"finely", "coarsely", "roughly", "thinly", "thickly", "lightly", "firmly", "loosely", "freshly", "very",
	"well", "and",
)

// isDescriptor reports whether each part of a word is a descriptor, so
// "extra-large" is one too.
func isDescriptor(word string) bool {
	parts := strings.Fields(fold(word))
	for _, part := range parts {
		if !descriptors[part] {
			return false
		}
	}
	return len(parts) > 0
}

// maxDescriptors is the largest number of descriptors that the reader
// takes from one end of a name. It keeps the work small for a long line.
const maxDescriptors = 6

// minFuzzy is how alike two words must be to be the same word with a
// spelling error or another ending. "tomatos" and "tomato" pass; "paste"
// and "pasta" do not.
const minFuzzy = 0.85

// Resolve reads a line and finds its unit and its food in the group.
func (x *Index) Resolve(input string) Line {
	return x.ResolveParts(input, Parse(input, x.lex))
}

// ResolveParts finds the unit and the food of a line in the group, for a
// line that something other than Parse read into its parts.
func (x *Index) ResolveParts(input string, p Parsed) Line {
	if p.Unit != "" {
		if p.UnitText == "" {
			p.UnitText = p.Unit
		}
		// The name of the unit in the group, or the English name of a common unit.
		words := strings.Fields(p.Unit)
		if name, n := x.lex.unitAt(words); n == len(words) {
			p.Unit = name
		}
	}
	out := Line{Input: input, Quantity: p.Quantity, UnitText: p.UnitText, UnitName: p.Unit, FoodText: p.Food}
	if p.Unit != "" {
		out.Unit = x.units[fold(p.Unit)]
	}
	food, extra := x.findFood(p.Food)
	if food == nil && p.Unit == "" {
		// "2 garlic cloves": the unit comes after the food.
		words := strings.Fields(p.Food)
		if n := len(words); n >= 2 {
			if name, k := x.lex.unitAt(words[n-1:]); k > 0 && utf8.RuneCountInString(fold(words[n-1])) > 2 {
				if f, e := x.findFood(strings.Join(words[:n-1], " ")); f != nil {
					food, extra = f, e
					out.UnitText, out.UnitName, out.Unit = words[n-1], name, x.units[fold(name)]
					out.FoodText = strings.Join(words[:n-1], " ")
				}
			}
		}
	}
	out.Food = food
	if out.Unit == nil {
		out.UnitPlural = englishPlural(out.UnitName)
	}
	out.Note = joinNotes(append(extra, p.Note)...)
	return out
}

// findFood finds the food that a name means. notes are the words of the
// name that are not part of the food.
func (x *Index) findFood(name string) (food *recipes.Food, notes []string) {
	if strings.TrimSpace(name) == "" {
		return nil, nil
	}
	if f, n := x.described(name); f != nil {
		return f, n
	}
	// "butter or margarine": the first one is the food.
	if first, others, ok := strings.Cut(name, " or "); ok {
		if f, n := x.described(first); f != nil {
			return f, append(n, "or "+strings.TrimSpace(others))
		}
	}
	if f := x.fuzzy(fold(name)); f != nil {
		return f, nil
	}
	return nil, nil
}

// described finds a food by its name, and then by its name without the
// descriptors at its start and at its end.
func (x *Index) described(name string) (*recipes.Food, []string) {
	words := strings.Fields(name)
	lead := 0
	for lead < min(len(words)-1, maxDescriptors) && isDescriptor(words[lead]) {
		lead++
	}
	trail := 0
	for trail < min(len(words)-1, maxDescriptors) && isDescriptor(words[len(words)-1-trail]) {
		trail++
	}
	// The longest name comes first, so "ground beef" is found before "beef".
	for cut := 0; cut <= lead+trail; cut++ {
		for l := min(cut, lead); l >= 0; l-- {
			t := cut - l
			if t > trail || l+t >= len(words) {
				continue
			}
			if f := x.exact(fold(strings.Join(words[l:len(words)-t], " "))); f != nil {
				var notes []string
				if l > 0 {
					notes = append(notes, strings.Join(words[:l], " "))
				}
				if t > 0 {
					notes = append(notes, strings.Join(words[len(words)-t:], " "))
				}
				return f, notes
			}
		}
	}
	return nil, nil
}

// exact finds a food by a key: as it is, with its last word in the
// singular, and without its spaces.
func (x *Index) exact(key string) *recipes.Food {
	if key == "" {
		return nil
	}
	if f := x.foods[key]; f != nil {
		return f
	}
	head, last := "", key
	if i := strings.LastIndexByte(key, ' '); i >= 0 {
		head, last = key[:i+1], key[i+1:]
	}
	for _, s := range singulars(last)[1:] {
		if f := x.foods[head+s]; f != nil {
			return f
		}
	}
	return x.tight[strings.ReplaceAll(key, " ", "")]
}

// singulars gives a word and the singular forms that it can have in English.
func singulars(word string) []string {
	out := []string{word}
	switch {
	case strings.HasSuffix(word, "ies") && len(word) > 4:
		out = append(out, word[:len(word)-3]+"y")
	case strings.HasSuffix(word, "ves") && len(word) > 4:
		out = append(out, word[:len(word)-3]+"f", word[:len(word)-3]+"fe")
	}
	if strings.HasSuffix(word, "es") && len(word) > 3 {
		out = append(out, word[:len(word)-2])
	}
	if strings.HasSuffix(word, "s") && !strings.HasSuffix(word, "ss") && len(word) > 2 {
		out = append(out, word[:len(word)-1])
	}
	return out
}

// fuzzy finds the food whose name is the key with small differences. The
// two must have the same number of words, and each pair of words must be
// alike. This keeps "coconut milk" away from "coconut oil", which a
// comparison of the full texts calls alike.
func (x *Index) fuzzy(key string) *recipes.Food {
	words := strings.Fields(key)
	best, bestScore := "", 0.0
	for _, candidate := range x.byWords[len(words)] {
		score, ok := 0.0, true
		for i, w := range strings.Fields(candidate) {
			s := similarity(words[i], w)
			if s < minFuzzy {
				ok = false
				break
			}
			score += s
		}
		if ok && score > bestScore {
			best, bestScore = candidate, score
		}
	}
	if best == "" {
		return nil
	}
	return x.foods[best]
}

// similarity compares two words: 1 for the same word, 0 for words with no
// letter in the same order. It is two times the longest common subsequence
// divided by the two lengths. Words of three letters or fewer are the same
// or not alike.
func similarity(a, b string) float64 {
	if a == b {
		return 1
	}
	ra, rb := []rune(a), []rune(b)
	if len(ra) <= 3 || len(rb) <= 3 {
		return 0
	}
	// Two words with very different lengths cannot pass: skip the table.
	if short, long := min(len(ra), len(rb)), max(len(ra), len(rb)); float64(2*short)/float64(short+long) < minFuzzy {
		return 0
	}
	prev, cur := make([]int, len(rb)+1), make([]int, len(rb)+1)
	for i := 1; i <= len(ra); i++ {
		for j := 1; j <= len(rb); j++ {
			if ra[i-1] == rb[j-1] {
				cur[j] = prev[j-1] + 1
			} else {
				cur[j] = max(prev[j], cur[j-1])
			}
		}
		prev, cur = cur, prev
	}
	return float64(2*prev[len(rb)]) / float64(len(ra)+len(rb))
}

// UnitNamed finds a unit of the group by one of its spellings, or gives nil.
func (x *Index) UnitNamed(name string) *recipes.Unit { return x.units[fold(name)] }

// FoodNamed finds a food of the group by one of its names, also when the
// name is a plural of it or has other spaces. It does not guess: a name
// with a spelling error finds nothing.
func (x *Index) FoodNamed(name string) *recipes.Food { return x.exact(fold(name)) }
