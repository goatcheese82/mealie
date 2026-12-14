package ingredient

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/recipes"
)

func testIndex() *Index {
	unit := func(name, plural, abbreviation string, aliases ...string) UnitEntry {
		return UnitEntry{Aliases: aliases, Unit: recipes.Unit{
			ID: uuid.New(), Name: name, PluralName: plural, Abbreviation: abbreviation,
		}}
	}
	food := func(name, plural string, aliases ...string) FoodEntry {
		return FoodEntry{Aliases: aliases, Food: recipes.Food{ID: uuid.New(), Name: name, PluralName: plural}}
	}
	return NewIndex(
		[]UnitEntry{
			unit("cup", "cups", "c"), unit("tablespoon", "tablespoons", "tbsp"), unit("teaspoon", "teaspoons", "tsp"),
			unit("gram", "grams", "g"), unit("clove", "cloves", ""), unit("can", "cans", "", "tin", "tins"),
			unit("pinch", "pinches", ""), unit("stalk", "stalks", ""), unit("pound", "pounds", "lb"),
		},
		[]FoodEntry{
			food("egg", "eggs"), food("flour", ""), food("garlic", ""), food("tomato", "tomatoes"),
			food("coconut oil", ""), food("milk", ""), food("ground beef", ""), food("beef", ""),
			food("butter", ""), food("black pepper", "", "pepper"), food("olive oil", ""), food("zucchini", "zucchinis", "courgette"),
			food("cornstarch", ""), food("celery", ""), food("onion", "onions"), food("red onion", "red onions"),
			food("cherry", ""), food("bay leaf", ""), food("jalapeño", "jalapeños"), food("parsley", ""),
			food("tomato paste", ""), food("pasta", ""), food("chicken breast", "chicken breasts"), food("salt", ""),
			food("clove", "cloves"), food("cinnamon", ""), food("lemon", "lemons"), food("all-purpose flour", ""),
		},
	)
}

func TestResolve(t *testing.T) {
	x := testIndex()
	tests := []struct {
		line     string
		quantity float64
		unit     string // name of the matched unit
		unitText string
		food     string // name of the matched food
		foodText string
		note     string
	}{
		{"2 cups flour, sifted", 2, "cup", "cups", "flour", "flour", "sifted"},
		{"2 c. Flour", 2, "cup", "c", "flour", "Flour", ""},
		{"1 cup all purpose flour", 1, "cup", "cup", "all-purpose flour", "all purpose flour", ""},
		// The plural name, and a plural that the food does not give.
		{"3 eggs", 3, "", "", "egg", "eggs", ""},
		{"1 lb cherries", 1, "pound", "lb", "cherry", "cherries", ""},
		{"2 bay leaves", 2, "", "", "bay leaf", "bay leaves", ""},
		// Descriptors go to the note when the rest is a food.
		{"2 large eggs", 2, "", "", "egg", "large eggs", "large"},
		{"2 extra-large eggs, beaten", 2, "", "", "egg", "extra-large eggs", "extra-large, beaten"},
		{"1 cup finely chopped fresh parsley", 1, "cup", "cup", "parsley", "finely chopped fresh parsley", "finely chopped fresh"},
		{"2 tomatoes diced", 2, "", "", "tomato", "tomatoes diced", "diced"},
		{"1 (14 oz) can diced tomatoes, drained", 1, "can", "can", "tomato", "diced tomatoes", "diced, 14 oz, drained"},
		// The longest name wins.
		{"1 lb ground beef", 1, "pound", "lb", "ground beef", "ground beef", ""},
		{"1 lb lean ground beef", 1, "pound", "lb", "ground beef", "lean ground beef", "lean"},
		{"1 red onion, sliced", 1, "", "", "red onion", "red onion", "sliced"},
		// A word that makes another food is not a descriptor.
		{"1 cup coconut milk", 1, "cup", "cup", "", "coconut milk", ""},
		{"1 tbsp tomato pasta", 1, "tablespoon", "tbsp", "", "tomato pasta", ""},
		{"1 cup chicken broth", 1, "cup", "cup", "", "chicken broth", ""},
		{"2 cups almond flour", 2, "cup", "cups", "", "almond flour", ""},
		// Aliases, accents and spaces.
		{"1 courgette", 1, "", "", "zucchini", "courgette", ""},
		{"2 jalapenos", 2, "", "", "jalapeño", "jalapenos", ""},
		{"1 tbsp corn starch", 1, "tablespoon", "tbsp", "cornstarch", "corn starch", ""},
		{"1 tin tomatoes", 1, "can", "tin", "tomato", "tomatoes", ""},
		{"Freshly ground pepper", none, "", "", "black pepper", "Freshly ground pepper", "Freshly ground"},
		// Spelling errors.
		{"2 zuchini", 2, "", "", "zucchini", "zuchini", ""},
		{"1 tbsp tomatoe paste", 1, "tablespoon", "tbsp", "tomato paste", "tomatoe paste", ""},
		{"2 chiken breasts", 2, "", "", "chicken breast", "chiken breasts", ""},
		// The unit after the food.
		{"2 garlic cloves, minced", 2, "clove", "cloves", "garlic", "garlic", "minced"},
		{"3 celery stalks", 3, "stalk", "stalks", "celery", "celery", ""},
		{"1 cinnamon stick", 1, "", "stick", "cinnamon", "cinnamon", ""},
		// A unit word alone is the food.
		{"4 whole cloves", 4, "", "", "", "whole cloves", ""},
		{"2 cloves", 2, "", "", "clove", "cloves", ""},
		// An alternative.
		{"2 tbsp butter or margarine", 2, "tablespoon", "tbsp", "butter", "butter or margarine", "or margarine"},
		// A unit that the group does not have.
		{"1 bunch parsley", 1, "", "bunch", "parsley", "parsley", ""},
		{"1 heaping tsp salt", 1, "teaspoon", "tsp", "salt", "salt", "heaping"},
		{"juice of 1 lemon", 1, "", "", "lemon", "lemon", "juice"},
		// Nothing to find.
		{"Salt and pepper to taste", none, "", "", "", "Salt and pepper", "to taste"},
		{"", none, "", "", "", "", ""},
	}
	for _, tt := range tests {
		got := x.Resolve(tt.line)
		quantity, unit, food := float64(none), "", ""
		if got.Quantity != nil {
			quantity = *got.Quantity
		}
		if got.Unit != nil {
			unit = got.Unit.Name
		}
		if got.Food != nil {
			food = got.Food.Name
		}
		if got.Input != tt.line || math.Abs(quantity-tt.quantity) > 1e-9 || unit != tt.unit || got.UnitText != tt.unitText ||
			food != tt.food || got.FoodText != tt.foodText || got.Note != tt.note {
			t.Errorf("Resolve(%q) = quantity %v, unit %q (%q), food %q (%q), note %q\nwant quantity %v, unit %q (%q), food %q (%q), note %q",
				tt.line, quantity, unit, got.UnitText, food, got.FoodText, got.Note,
				tt.quantity, tt.unit, tt.unitText, tt.food, tt.foodText, tt.note)
		}
	}
}

// A unit that the group does not have still has a name to make it with.
func TestResolveUnitName(t *testing.T) {
	got := testIndex().Resolve("2 bunches parsley")
	if got.Unit != nil || got.UnitText != "bunches" || got.UnitName != "bunch" || got.UnitPlural != "bunches" {
		t.Errorf("unit %v, text %q, name %q, plural %q", got.Unit, got.UnitText, got.UnitName, got.UnitPlural)
	}
	got = testIndex().Resolve("2 tins tomatoes")
	if got.Unit == nil || got.UnitName != "can" || got.UnitPlural != "" {
		t.Errorf("unit %v, name %q, plural %q", got.Unit, got.UnitName, got.UnitPlural)
	}
}

// A name wins over a plural name, and a plural name over an alias.
func TestIndexOrder(t *testing.T) {
	lime := FoodEntry{Food: recipes.Food{ID: uuid.New(), Name: "lime", PluralName: "limes"}, Aliases: []string{"citrus"}}
	lemon := FoodEntry{Food: recipes.Food{ID: uuid.New(), Name: "lemon"}, Aliases: []string{"limes", "citrus"}}
	limes := FoodEntry{Food: recipes.Food{ID: uuid.New(), Name: "Limes"}}
	x := NewIndex(nil, []FoodEntry{lemon, lime, limes})
	for name, want := range map[string]string{"limes": "Limes", "LIME": "lime", "citrus": "lemon", "lemon": "lemon"} {
		if got := x.Resolve("1 " + name).Food; got == nil || got.Name != want {
			t.Errorf("%q found %v, want %q", name, got, want)
		}
	}
}

func TestSimilarity(t *testing.T) {
	tests := []struct {
		a, b string
		pass bool
	}{
		{"tomato", "tomatos", true}, {"zucchini", "zuchini", true}, {"yogurt", "yoghurt", true},
		{"chili", "chilli", true}, {"paste", "pasta", false}, {"milk", "oil", false}, {"flour", "floor", false},
		{"egg", "eggs", false}, {"ham", "jam", false}, {"lime", "lima", false}, {"salt", "malt", false},
		{"cumin", "curcumin", false}, {"same", "same", true},
	}
	for _, tt := range tests {
		if got := similarity(tt.a, tt.b) >= minFuzzy; got != tt.pass {
			t.Errorf("similarity(%q, %q) = %v, pass %v, want %v", tt.a, tt.b, similarity(tt.a, tt.b), got, tt.pass)
		}
	}
}

// A long line of words that the reader knows must not take a long time.
func TestResolveLongLines(t *testing.T) {
	x := testIndex()
	lines := []string{
		strings.Repeat("chopped ", 256),
		strings.Repeat("optional ", 227),
		strings.Repeat("1 cup plus ", 186),
		strings.Repeat("(", 2048),
		strings.Repeat("a of ", 409),
		strings.Repeat("zucchinis ", 204),
		"1 " + strings.Repeat("x", 2046),
		strings.Repeat("1/2 ", 512),
		strings.Repeat("fresh or ", 227),
	}
	start := time.Now()
	for range 20 {
		for _, line := range lines {
			x.Resolve(line)
		}
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("180 long lines took %v", took)
	}
}

// ResolveParts takes the parts of a line from another reader, such as a
// language model, and finds the unit and the food of the group.
func TestResolveParts(t *testing.T) {
	x := NewIndex(
		[]UnitEntry{{Unit: recipes.Unit{Name: "gram", Abbreviation: "g"}, Aliases: []string{"grammes"}}},
		[]FoodEntry{{Food: recipes.Food{Name: "flour"}, Aliases: []string{"farine"}}, {Food: recipes.Food{Name: "garlic"}}},
	)
	q := 250.0
	got := x.ResolveParts("250 grammes de farine", Parsed{Quantity: &q, Unit: "grammes", Food: "farine", Note: "tamisée"})
	if got.Input != "250 grammes de farine" || got.Quantity == nil || *got.Quantity != 250 || got.Unit == nil || got.Unit.Name != "gram" ||
		got.UnitText != "grammes" || got.UnitName != "gram" || got.Food == nil || got.Food.Name != "flour" || got.FoodText != "farine" || got.Note != "tamisée" {
		t.Errorf("a unit and a food by their aliases: %+v", got)
	}
	// A common English unit that the group does not have: a name to make it with.
	got = x.ResolveParts("2 tbsp oil", Parsed{Unit: "tbsp", Food: "oil"})
	if got.Unit != nil || got.UnitName != "tablespoon" || got.UnitText != "tbsp" || got.UnitPlural != "tablespoons" || got.Food != nil || got.FoodText != "oil" {
		t.Errorf("a common unit: %+v", got)
	}
	// A unit that nothing knows stays as the reader gave it.
	got = x.ResolveParts("1 Becher Sahne", Parsed{Unit: "Becher", Food: "Sahne"})
	if got.Unit != nil || got.UnitName != "Becher" || got.UnitText != "Becher" {
		t.Errorf("an unknown unit: %+v", got)
	}
	// The reader put the unit in the food.
	got = x.ResolveParts("2 garlic cloves", Parsed{Food: "garlic cloves"})
	if got.Food == nil || got.Food.Name != "garlic" || got.UnitName != "clove" {
		t.Errorf("a unit after the food: %+v", got)
	}
	// Nothing but a note.
	got = x.ResolveParts("sel", Parsed{Note: "sel"})
	if got.Unit != nil || got.Food != nil || got.Note != "sel" || got.UnitText != "" {
		t.Errorf("a note only: %+v", got)
	}
}
