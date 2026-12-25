package mstodo

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/ingredient"
	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/shopping"
)

func TestItemFor(t *testing.T) {
	gallon := &recipes.Unit{ID: uuid.Must(uuid.NewV7()), Name: "gallon", PluralName: "gallons"}
	egg := &recipes.Food{ID: uuid.Must(uuid.NewV7()), Name: "egg", PluralName: "eggs"}
	milk := &recipes.Food{ID: uuid.Must(uuid.NewV7()), Name: "milk"}
	q := func(v float64) *float64 { return &v }
	for _, c := range []struct {
		text string
		line ingredient.Line
		want shopping.ItemInput
	}{
		{"12 eggs", ingredient.Line{Quantity: q(12), Food: egg, FoodText: "eggs"}, shopping.ItemInput{Quantity: 12, FoodID: &egg.ID}},
		{
			"two gallons of milk, whole",
			ingredient.Line{Quantity: q(2), Unit: gallon, UnitText: "gallons", Food: milk, FoodText: "milk", Note: "whole"},
			shopping.ItemInput{Quantity: 2, UnitID: &gallon.ID, FoodID: &milk.ID, Note: "whole"},
		},
		// The reader leaves out "dozen" and "half".
		{"2 dozen eggs", ingredient.Line{Quantity: q(2), Food: egg, FoodText: "eggs"}, shopping.ItemInput{Note: "2 dozen eggs"}},
		{
			"half gallon of milk",
			ingredient.Line{Unit: gallon, UnitText: "gallons", Food: milk, FoodText: "milk"},
			shopping.ItemInput{Note: "half gallon of milk"},
		},
		// Nothing that the group has.
		{"birthday card for mom", ingredient.Line{FoodText: "birthday card", Note: "for mom"}, shopping.ItemInput{Note: "birthday card for mom"}},
		{"6 paper towels", ingredient.Line{Quantity: q(6), FoodText: "paper towels"}, shopping.ItemInput{Quantity: 6, Note: "paper towels"}},
		{" bread ", ingredient.Line{}, shopping.ItemInput{Note: "bread"}},
		// A unit that the group does not have goes to the note with the food.
		{"2 crates oranges", ingredient.Line{Quantity: q(2), UnitText: "crates", FoodText: "oranges"}, shopping.ItemInput{Quantity: 2, Note: "crates oranges"}},
		// A number that is too large for an item stays text.
		{"10000000 eggs", ingredient.Line{Quantity: q(1e7), Food: egg, FoodText: "eggs"}, shopping.ItemInput{Note: "10000000 eggs"}},
	} {
		got := itemFor(c.line, c.text)
		same := got.Quantity == c.want.Quantity && got.Note == c.want.Note &&
			(got.UnitID == nil) == (c.want.UnitID == nil) && (got.FoodID == nil) == (c.want.FoodID == nil) &&
			(got.UnitID == nil || *got.UnitID == *c.want.UnitID) && (got.FoodID == nil || *got.FoodID == *c.want.FoodID)
		if !same {
			t.Errorf("itemFor(%q) = %+v, want %+v", c.text, got, c.want)
		}
	}
}

func TestIsItem(t *testing.T) {
	unit, food := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	item := shopping.Item{Quantity: 2, Unit: &shopping.Unit{ID: unit}, Food: &shopping.Food{ID: food}, Note: "Whole"}
	in := shopping.ItemInput{Quantity: 2.0004, UnitID: &unit, FoodID: &food, Note: " whole"}
	if !isItem(item, in) {
		t.Error("the same thing and the same amount are not the same item")
	}
	other := uuid.Must(uuid.NewV7())
	for name, in := range map[string]shopping.ItemInput{
		"another amount": {Quantity: 3, UnitID: &unit, FoodID: &food, Note: "whole"},
		"no unit":        {Quantity: 2, FoodID: &food, Note: "whole"},
		"another food":   {Quantity: 2, UnitID: &unit, FoodID: &other, Note: "whole"},
		"another note":   {Quantity: 2, UnitID: &unit, FoodID: &food},
	} {
		if isItem(item, in) {
			t.Errorf("%s is the same item", name)
		}
	}
}

func TestShort(t *testing.T) {
	if got := short("  2 cups \n milk "); got != "2 cups milk" {
		t.Errorf("short = %q", got)
	}
	long := strings.Repeat("é", 300)
	if got := []rune(short(long)); len(got) != maxTitle || got[maxTitle-1] != '…' {
		t.Errorf("a long text has %d characters", len(got))
	}
}
