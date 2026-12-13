package ingredient

import "strings"

// englishUnits gives the usual spellings of common units. The key of each
// entry is the name that Mealie's English starter units use, so a group
// that has those units gets a match for all spellings. A unit that the
// group does not have is still found in the line, and the caller can make it.
var englishUnits = map[string][]string{
	"teaspoon":    {"teaspoons", "tsp", "tsps", "tspn"},
	"tablespoon":  {"tablespoons", "tbsp", "tbsps", "tbs", "tbl", "tblsp", "tblsps"},
	"cup":         {"cups", "c"},
	"fluid ounce": {"fluid ounces", "fl oz", "floz", "fl ounce", "fl ounces"},
	"pint":        {"pints", "pt", "pts"},
	"quart":       {"quarts", "qt", "qts"},
	"gallon":      {"gallons", "gal", "gals"},
	"milliliter":  {"milliliters", "millilitre", "millilitres", "ml", "mls"},
	"centiliter":  {"centiliters", "centilitre", "centilitres", "cl"},
	"deciliter":   {"deciliters", "decilitre", "decilitres", "dl"},
	"liter":       {"liters", "litre", "litres", "l", "ltr"},
	"pound":       {"pounds", "lb", "lbs"},
	"ounce":       {"ounces", "oz", "ozs"},
	"gram":        {"grams", "gramme", "grammes", "g", "gr", "gm", "gms"},
	"kilogram":    {"kilograms", "kilo", "kilos", "kg", "kgs"},
	"milligram":   {"milligrams", "mg"},
	"splash":      {"splashes"},
	"dash":        {"dashes"},
	"serving":     {"servings"},
	"head":        {"heads"},
	"clove":       {"cloves"},
	"can":         {"cans"},
	"bunch":       {"bunches"},
	"pack":        {"packs"},
	"pinch":       {"pinches"},
	"sprig":       {"sprigs"},
	"slice":       {"slices"},
	"stalk":       {"stalks"},
	"sheet":       {"sheets"},
	"drop":        {"drops"},
	// These are not in the starter units.
	"stick":     {"sticks"},
	"tin":       {"tins"},
	"jar":       {"jars"},
	"bottle":    {"bottles"},
	"package":   {"packages", "pkg", "pkgs"},
	"packet":    {"packets"},
	"bag":       {"bags"},
	"box":       {"boxes"},
	"container": {"containers"},
	"carton":    {"cartons"},
	"handful":   {"handfuls"},
	"piece":     {"pieces", "pc", "pcs"},
	"cube":      {"cubes"},
	"knob":      {"knobs"},
	"ear":       {"ears"},
	"strip":     {"strips"},
	"scoop":     {"scoops"},
}

// englishPlural gives the plural name of a common English unit, or "" for
// another name. The plural is the first spelling of each entry.
func englishPlural(name string) string {
	if spellings := englishUnits[name]; len(spellings) > 0 {
		return spellings[0]
	}
	return ""
}

// builtin maps each spelling to the name of its unit.
var builtin = func() map[string]string {
	out := map[string]string{}
	for name, spellings := range englishUnits {
		out[fold(name)] = name
		for _, s := range spellings {
			out[fold(s)] = name
		}
	}
	return out
}()

// maxUnitWords is the largest number of words in the name of a unit that
// the reader looks for, as in "fl oz".
const maxUnitWords = 3

// sizeWords can stand between a quantity and a unit: "1 heaping tablespoon".
var sizeWords = set("heaping", "heaped", "scant", "level", "rounded", "generous", "large", "small",
	"medium", "big", "good", "whole", "packed")

func set(words ...string) map[string]bool {
	out := make(map[string]bool, len(words))
	for _, w := range words {
		out[w] = true
	}
	return out
}

// Lexicon knows the words that are units: the units of a group and the
// common English units.
type Lexicon struct {
	// group maps each spelling of a unit of the group to the name of the unit.
	group map[string]string
}

// NewLexicon returns a Lexicon. spellings maps each spelling of a unit of
// the group to the name of that unit. It can be nil.
func NewLexicon(spellings map[string]string) *Lexicon {
	l := &Lexicon{group: make(map[string]string, len(spellings))}
	for spelling, name := range spellings {
		if key := fold(spelling); key != "" {
			l.group[key] = name
		}
	}
	return l
}

// unitAt looks for a unit at the start of the words. It returns the name
// of the unit and the number of words that it has, or 0 when there is none.
// The longest name wins, so "fl oz" is not "fl" and then "oz".
func (l *Lexicon) unitAt(words []string) (name string, n int) {
	for k := min(maxUnitWords, len(words)); k >= 1; k-- {
		raw := strings.Join(words[:k], " ")
		if strings.ContainsAny(raw, ",;:()/") {
			continue
		}
		key := fold(raw)
		if key == "" {
			continue
		}
		if name, ok := l.group[key]; ok {
			return name, k
		}
		// "T" is a tablespoon and "t" is a teaspoon in American recipes.
		switch strings.TrimSuffix(raw, ".") {
		case "T":
			return "tablespoon", k
		case "t":
			return "teaspoon", k
		}
		if name, ok := builtin[key]; ok {
			return name, k
		}
	}
	return "", 0
}
