package ingredient

import (
	"math"
	"testing"
)

// none marks a line without a quantity in the tables.
const none = -1

func TestParse(t *testing.T) {
	tests := []struct {
		line     string
		quantity float64
		unit     string
		food     string
		note     string
	}{
		// Numbers.
		{"2 cups flour, sifted", 2, "cup", "flour", "sifted"},
		{"1 1/2 cups all-purpose flour", 1.5, "cup", "all-purpose flour", ""},
		{"1½ tsp salt", 1.5, "teaspoon", "salt", ""},
		{"1 ½ tsp salt", 1.5, "teaspoon", "salt", ""},
		{"½ cup sugar", 0.5, "cup", "sugar", ""},
		{"1-1/2 cups water", 1.5, "cup", "water", ""},
		{"3 1/2 oz dark chocolate", 3.5, "ounce", "dark chocolate", ""},
		{"1⁄4 cup oil", 0.25, "cup", "oil", ""},
		{"1,5 l milk", 1.5, "liter", "milk", ""},
		{"0,5 l water", 0.5, "liter", "water", ""},
		{"1,000 g flour", 1000, "gram", "flour", ""},
		{"0.25 tsp nutmeg", 0.25, "teaspoon", "nutmeg", ""},
		{"1/0 cup air", none, "", "1/0 cup air", ""},
		{"2", 2, "", "", ""},
		// Ranges.
		{"2-3 tbsp olive oil", 2, "tablespoon", "olive oil", "2-3 tbsp"},
		{"2 to 3 cloves garlic, minced", 2, "clove", "garlic", "2 to 3 cloves, minced"},
		{"1/2-1 tsp chili flakes", 0.5, "teaspoon", "chili flakes", "1/2-1 tsp"},
		{"1 or 2 carrots", 1, "", "carrots", "1 or 2"},
		{"2 – 3 apples", 2, "", "apples", "2 – 3"},
		// Number words.
		{"One 14-ounce can coconut milk", 1, "can", "coconut milk", "14-ounce"},
		{"two eggs", 2, "", "eggs", ""},
		{"a pinch of salt", 1, "pinch", "salt", ""},
		{"a ripe banana", 1, "", "ripe banana", ""},
		{"a few basil leaves", none, "", "a few basil leaves", ""},
		{"an onion", 1, "", "onion", ""},
		{"half a lemon", 0.5, "", "lemon", ""},
		{"half cup milk", 0.5, "cup", "milk", ""},
		{"Half and half", none, "", "Half and half", ""},
		// Units.
		{"500g flour", 500, "gram", "flour", ""},
		{"1.5kg potatoes", 1.5, "kilogram", "potatoes", ""},
		{"2 T butter", 2, "tablespoon", "butter", ""},
		{"1 t. vanilla", 1, "teaspoon", "vanilla", ""},
		{"2 Tbsp. sugar", 2, "tablespoon", "sugar", ""},
		{"2 TBSP sugar", 2, "tablespoon", "sugar", ""},
		{"3 c. water", 3, "cup", "water", ""},
		{"4 fl oz cream", 4, "fluid ounce", "cream", ""},
		{"1 fl. oz. rum", 1, "fluid ounce", "rum", ""},
		{"1 lb. ground beef", 1, "pound", "ground beef", ""},
		{"12 oz. pasta", 12, "ounce", "pasta", ""},
		{"2 slices of bread", 2, "slice", "bread", ""},
		{"1 knob of butter", 1, "knob", "butter", ""},
		{"1 pkg cream cheese", 1, "package", "cream cheese", ""},
		{"1 stick butter, softened", 1, "stick", "butter", "softened"},
		{"Pinch of salt", none, "pinch", "salt", ""},
		{"dash hot sauce", none, "dash", "hot sauce", ""},
		{"1 heaping tablespoon cocoa powder", 1, "tablespoon", "cocoa powder", "heaping"},
		{"1 small head of cabbage", 1, "head", "cabbage", "small"},
		{"a generous pinch of saffron", 1, "pinch", "saffron", "generous"},
		// A unit word with nothing after it is the food.
		{"2 cloves", 2, "", "cloves", ""},
		{"4 whole cloves", 4, "", "whole cloves", ""},
		{"1 can", 1, "", "can", ""},
		// No unit.
		{"2 large eggs", 2, "", "large eggs", ""},
		{"3 eggs", 3, "", "eggs", ""},
		{"2 x-large eggs", 2, "", "x-large eggs", ""},
		{"1 ripe banana", 1, "", "ripe banana", ""},
		{"2 garlic cloves", 2, "", "garlic cloves", ""},
		// Sizes and second measures.
		{"1 (14 oz) can diced tomatoes, drained", 1, "can", "diced tomatoes", "14 oz, drained"},
		{"2 x 400g tins chopped tomatoes", 2, "tin", "chopped tomatoes", "400g"},
		{"2 × 400 g tins chopped tomatoes", 2, "tin", "chopped tomatoes", "400 g"},
		{"1 28 oz can crushed tomatoes", 1, "can", "crushed tomatoes", "28 oz"},
		{"2 14-ounce cans black beans, rinsed and drained", 2, "can", "black beans", "14-ounce, rinsed and drained"},
		{"2 cups (250 g) flour", 2, "cup", "flour", "250 g"},
		{"2 lbs chicken thighs (boneless, skinless)", 2, "pound", "chicken thighs", "boneless, skinless"},
		{"1 cup plus 2 tablespoons flour", 1, "cup", "flour", "plus 2 tablespoons"},
		{"1 tbsp + 1 tsp soy sauce", 1, "tablespoon", "soy sauce", "+ 1 tsp"},
		{"juice of 1 lemon", 1, "", "lemon", "juice"},
		{"Juice and zest of 2 limes", 2, "", "limes", "Juice and zest"},
		// Notes.
		{"Salt and pepper to taste", none, "", "Salt and pepper", "to taste"},
		{"Salt, to taste", none, "", "Salt", "to taste"},
		{"olive oil, for frying", none, "", "olive oil", "for frying"},
		{"1 onion - chopped", 1, "", "onion", "chopped"},
		{"2 tbsp olive oil plus more for drizzling", 2, "tablespoon", "olive oil", "plus more for drizzling"},
		{"1 cup parmesan optional", 1, "cup", "parmesan", "optional"},
		{"1 tsp salt or to taste", 1, "teaspoon", "salt", "or to taste"},
		{"1 cup sugar; divided", 1, "cup", "sugar", "divided"},
		// What sites put around a line.
		{"• 2 cups milk", 2, "cup", "milk", ""},
		{"▢ 1/4 cup water*", 0.25, "cup", "water", ""},
		{"- 1 egg", 1, "", "egg", ""},
		{"  2 cups\tmilk  ", 2, "cup", "milk", ""},
		{"1 cup rice.", 1, "cup", "rice", ""},
		// Lines that are not an ingredient stay text.
		{"", none, "", "", ""},
		{"(optional)", none, "", "(optional)", ""},
		{"For the sauce:", none, "", "For the sauce:", ""},
		{"1 cup (unclosed flour", 1, "cup", "(unclosed flour", ""},
		{"Freshly ground black pepper", none, "", "Freshly ground black pepper", ""},
	}
	for _, tt := range tests {
		got := Parse(tt.line, nil)
		quantity := float64(none)
		if got.Quantity != nil {
			quantity = *got.Quantity
		}
		if math.Abs(quantity-tt.quantity) > 1e-9 || got.Unit != tt.unit || got.Food != tt.food || got.Note != tt.note {
			t.Errorf("Parse(%q) = quantity %v, unit %q, food %q, note %q; want %v, %q, %q, %q",
				tt.line, quantity, got.Unit, got.Food, got.Note, tt.quantity, tt.unit, tt.food, tt.note)
		}
	}
}

func TestParseUnitText(t *testing.T) {
	for line, want := range map[string]string{
		"2 Tbsp. sugar":   "Tbsp",
		"1 fl. oz. rum":   "fl. oz",
		"3 cups flour":    "cups",
		"1 heaping T oil": "T",
		"3 eggs":          "",
	} {
		if got := Parse(line, nil).UnitText; got != want {
			t.Errorf("Parse(%q).UnitText = %q, want %q", line, got, want)
		}
	}
}

// The units of a group come before the English units, so a group in
// another language gets its own units.
func TestParseGroupUnits(t *testing.T) {
	lex := NewLexicon(map[string]string{
		"Esslöffel": "Esslöffel", "EL": "Esslöffel", "Prise": "Prise", "Prisen": "Prise",
		"t": "Tonne", "Becher": "Becher",
	})
	tests := []struct {
		line     string
		quantity float64
		unit     string
		food     string
	}{
		{"2 EL Öl", 2, "Esslöffel", "Öl"},
		{"2 Essloffel Öl", 2, "Esslöffel", "Öl"},
		{"1 Prise Salz", 1, "Prise", "Salz"},
		{"1,5 Becher Sahne", 1.5, "Becher", "Sahne"},
		// The group says what "t" is, in both cases.
		{"1 t Mehl", 1, "Tonne", "Mehl"},
		{"1 T Mehl", 1, "Tonne", "Mehl"},
		// An English unit is still found.
		{"200 g Mehl", 200, "gram", "Mehl"},
	}
	for _, tt := range tests {
		got := Parse(tt.line, lex)
		if got.Quantity == nil || *got.Quantity != tt.quantity || got.Unit != tt.unit || got.Food != tt.food {
			t.Errorf("Parse(%q) = %+v, want %v %q %q", tt.line, got, tt.quantity, tt.unit, tt.food)
		}
	}
}

func TestNumber(t *testing.T) {
	tests := []struct {
		in   string
		want float64
		n    int
		ok   bool
	}{
		{"2", 2, 1, true}, {"2.5", 2.5, 3, true}, {"2,5", 2.5, 3, true}, {"1/2", 0.5, 3, true},
		{"1 1/2", 1.5, 5, true}, {"1 / 2", 0.5, 5, true}, {"12,345", 12345, 6, true}, {"0,125", 0.125, 5, true},
		{"1,2345", 1.2345, 6, true}, {"3abc", 3, 1, true}, {"2, chopped", 2, 1, true}, {"1/0", 0, 0, false},
		{"abc", 0, 0, false}, {"", 0, 0, false}, {"99999999999999999999", 0, 0, false},
	}
	for _, tt := range tests {
		v, n, ok := number(tt.in)
		if ok != tt.ok || n != tt.n || math.Abs(v-tt.want) > 1e-9 {
			t.Errorf("number(%q) = %v, %d, %v; want %v, %d, %v", tt.in, v, n, ok, tt.want, tt.n, tt.ok)
		}
	}
}

func TestSplitParens(t *testing.T) {
	tests := []struct {
		in     string
		rest   string
		parens []string
	}{
		{"1 (14 oz) can tomatoes", "1 can tomatoes", []string{"14 oz"}},
		{"flour (sifted), divided", "flour, divided", []string{"sifted"}},
		{"a (b (c)) d (e)", "a d", []string{"b (c)", "e"}},
		{"(all of it)", "(all of it)", nil},
		{"no (end", "no (end", nil},
		{"stray ) here", "stray ) here", nil},
		{"empty () parens", "empty parens", nil},
	}
	for _, tt := range tests {
		rest, parens := splitParens(tt.in)
		if rest != tt.rest || len(parens) != len(tt.parens) {
			t.Errorf("splitParens(%q) = %q, %q; want %q, %q", tt.in, rest, parens, tt.rest, tt.parens)
			continue
		}
		for i := range parens {
			if parens[i] != tt.parens[i] {
				t.Errorf("splitParens(%q) = %q, %q; want %q, %q", tt.in, rest, parens, tt.rest, tt.parens)
			}
		}
	}
}

// A line from the web can be any text. The reader must not fail on it.
func FuzzParse(f *testing.F) {
	for _, seed := range []string{
		"2 cups flour, sifted", "1 (14 oz) can", "½", "1/0", "((((", "))))", "2 x", "a", "half", "1 cup plus",
		"juice of 1", "1-", "1 to", "\x00\xff", "2 14-ounce", "1 T.", ", , ,", "plus more",
	} {
		f.Add(seed)
	}
	lex := NewLexicon(map[string]string{"EL": "Esslöffel"})
	f.Fuzz(func(t *testing.T, line string) {
		Parse(line, lex)
		NewIndex(nil, nil).Resolve(line)
	})
}
