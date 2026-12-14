package shopping

import (
	"fmt"
	"math"
	"testing"

	"github.com/google/uuid"
)

func id(n int) uuid.UUID { return uuid.MustParse(fmt.Sprintf("00000000-0000-7000-8000-%012x", n)) }

var (
	cup, ml, gram, ounce, stick, pinch, tbsp = id(1), id(2), id(3), id(4), id(5), id(6), id(7)
	milk, butter                             = id(0xa1), id(0xa2)
	soup, pancakes                           = id(0xb1), id(0xb2)
	dairy                                    = id(0xc1)
)

func ptr(u uuid.UUID) *uuid.UUID { return &u }

func newSheet() *sheet {
	n := 0xf000
	return &sheet{
		measures: map[uuid.UUID]Measure{
			cup:   {1, "cup"},
			ml:    {1, "milliliter"},
			gram:  {1, "gram"},
			ounce: {1, "ounce"},
			stick: {113, "gram"},
			tbsp:  {0.5, "fluid_ounce"},
		},
		newID: func() uuid.UUID { n++; return id(n) },
	}
}

// live gives the items that are on the sheet after a change.
func live(sh *sheet) []*line {
	var out []*line
	for _, l := range sh.lines {
		if !l.gone {
			out = append(out, l)
		}
	}
	return out
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-4 }

func TestSizes(t *testing.T) {
	for _, tc := range []struct {
		a, b   Measure
		ok     bool
		aOverB float64
	}{
		{Measure{1, "cup"}, Measure{1, "milliliter"}, true, 236.5882365},
		{Measure{1, "liter"}, Measure{1, "cup"}, true, 1000 / 236.5882365},
		{Measure{1, "pound"}, Measure{1, "ounce"}, true, 16},
		{Measure{113, "gram"}, Measure{1, "kilogram"}, true, 0.113},
		// An ounce next to a volume is a fluid ounce.
		{Measure{1, "ounce"}, Measure{1, "cup"}, true, 0.125},
		{Measure{1, "cup"}, Measure{8, "ounce"}, true, 1},
		{Measure{1, "ounce"}, Measure{1, "fluid_ounce"}, true, 1},
		{Measure{1, "gram"}, Measure{1, "cup"}, false, 0},
		{Measure{1, "cup"}, Measure{1, "pound"}, false, 0},
		{Measure{1, "smidgen"}, Measure{1, "cup"}, false, 0},
		{Measure{0, "cup"}, Measure{1, "cup"}, false, 0},
	} {
		a, b, ok := sizes(tc.a, tc.b)
		if ok != tc.ok || (ok && !near(a/b, tc.aOverB)) {
			t.Errorf("sizes(%v, %v) = %v, %v, %v; want ok %v and a/b %v", tc.a, tc.b, a, b, ok, tc.ok, tc.aOverB)
		}
	}
}

func TestCanMerge(t *testing.T) {
	sh := newSheet()
	for _, tc := range []struct {
		name string
		a, b line
		want bool
	}{
		{"same food and unit", line{FoodID: ptr(milk), UnitID: ptr(cup)}, line{FoodID: ptr(milk), UnitID: ptr(cup)}, true},
		{"same food, notes differ", line{FoodID: ptr(milk), Note: "whole"}, line{FoodID: ptr(milk), Note: "cold"}, true},
		{"same food, units convert", line{FoodID: ptr(milk), UnitID: ptr(cup)}, line{FoodID: ptr(milk), UnitID: ptr(ml)}, true},
		{"same food, ounce and cup", line{FoodID: ptr(milk), UnitID: ptr(ounce)}, line{FoodID: ptr(milk), UnitID: ptr(cup)}, true},
		{"same food, volume and weight", line{FoodID: ptr(milk), UnitID: ptr(cup)}, line{FoodID: ptr(milk), UnitID: ptr(gram)}, false},
		{"same food, a unit and no unit", line{FoodID: ptr(milk), UnitID: ptr(cup)}, line{FoodID: ptr(milk)}, false},
		{"same food, a unit without a measure", line{FoodID: ptr(milk), UnitID: ptr(pinch)}, line{FoodID: ptr(milk), UnitID: ptr(gram)}, false},
		{"same unit without a measure", line{FoodID: ptr(milk), UnitID: ptr(pinch)}, line{FoodID: ptr(milk), UnitID: ptr(pinch)}, true},
		{"different foods", line{FoodID: ptr(milk)}, line{FoodID: ptr(butter)}, false},
		{"a food and a note", line{FoodID: ptr(milk)}, line{Note: "milk"}, false},
		{"same note", line{Note: "Paper towels"}, line{Note: " paper towels "}, true},
		{"different notes", line{Note: "paper towels"}, line{Note: "soap"}, false},
		{"one is checked", line{FoodID: ptr(milk), Checked: true}, line{FoodID: ptr(milk)}, false},
		{"one is gone", line{FoodID: ptr(milk), gone: true}, line{FoodID: ptr(milk)}, false},
	} {
		if got := sh.canMerge(&tc.a, &tc.b); got != tc.want {
			t.Errorf("%s: canMerge = %v, want %v", tc.name, got, tc.want)
		}
		if got := sh.canMerge(&tc.b, &tc.a); got != tc.want {
			t.Errorf("%s, the other way: canMerge = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestAdd(t *testing.T) {
	t.Run("the same thing becomes one item", func(t *testing.T) {
		sh := newSheet()
		first := sh.add(line{FoodID: ptr(milk), UnitID: ptr(cup), Quantity: 1, Note: "whole"}, guess)
		sh.add(line{Note: "soap"}, guess)
		got := sh.add(line{FoodID: ptr(milk), UnitID: ptr(cup), Quantity: 0.5, Note: "cold", LabelID: ptr(dairy)}, guess)
		if got != first || len(live(sh)) != 2 {
			t.Fatalf("the item did not merge: %d items", len(live(sh)))
		}
		if !near(first.Quantity, 1.5) || first.Note != "whole | cold" || !equalID(first.LabelID, &dairy) || !first.dirty {
			t.Errorf("merged item: %+v", *first)
		}
		// The same note a second time is not in the note two times.
		sh.add(line{FoodID: ptr(milk), UnitID: ptr(cup), Quantity: 1, Note: "Cold"}, guess)
		if first.Note != "whole | cold" || !near(first.Quantity, 2.5) {
			t.Errorf("after the third: %+v", *first)
		}
	})

	t.Run("a new item goes to the end", func(t *testing.T) {
		sh := newSheet()
		sh.lines = []*line{{ID: id(1), Position: 4, Note: "soap"}, {ID: id(2), Position: 9, Note: "salt", Checked: true}}
		got := sh.add(line{Note: "salt", Checked: true}, guess)
		if got.Position != 10 || !got.fresh || !got.dirty || got.Checked || got.ID == uuid.Nil {
			t.Errorf("new item: %+v", *got)
		}
	})

	t.Run("units that convert", func(t *testing.T) {
		sh := newSheet()
		item := sh.add(line{FoodID: ptr(milk), UnitID: ptr(ml), Quantity: 100}, guess)
		// 100 ml and 1 cup are 1.42 cups: the larger unit.
		sh.add(line{FoodID: ptr(milk), UnitID: ptr(cup), Quantity: 1}, guess)
		if !equalID(item.UnitID, &cup) || !near(item.Quantity, 1+100/236.5882365) {
			t.Errorf("ml and cup: %v of %v", item.Quantity, item.UnitID)
		}

		sh = newSheet()
		item = sh.add(line{FoodID: ptr(milk), UnitID: ptr(cup), Quantity: 0.25}, guess)
		// A quarter cup and 2 tablespoons are less than 1 cup: the smaller unit.
		sh.add(line{FoodID: ptr(milk), UnitID: ptr(tbsp), Quantity: 2}, guess)
		if !equalID(item.UnitID, &tbsp) || !near(item.Quantity, 6) {
			t.Errorf("cup and tablespoon: %v of %v", item.Quantity, item.UnitID)
		}

		sh = newSheet()
		item = sh.add(line{FoodID: ptr(butter), UnitID: ptr(stick), Quantity: 1}, guess)
		sh.add(line{FoodID: ptr(butter), UnitID: ptr(gram), Quantity: 113}, guess)
		if !equalID(item.UnitID, &stick) || !near(item.Quantity, 2) {
			t.Errorf("stick and gram: %v of %v", item.Quantity, item.UnitID)
		}
	})

	t.Run("no amount", func(t *testing.T) {
		sh := newSheet()
		item := sh.add(line{FoodID: ptr(milk)}, guess)
		sh.add(line{FoodID: ptr(milk)}, guess)
		if item.Quantity != 0 || len(live(sh)) != 1 {
			t.Errorf("two items without an amount: %+v", *item)
		}
		sh.add(line{FoodID: ptr(milk), Quantity: 2}, guess)
		if item.Quantity != 2 {
			t.Errorf("with an amount: %v", item.Quantity)
		}
	})
}

func TestParts(t *testing.T) {
	t.Run("a recipe a second time has more batches", func(t *testing.T) {
		sh := newSheet()
		item := sh.add(line{FoodID: ptr(milk), UnitID: ptr(cup), Quantity: 2, Parts: []Part{{RecipeID: soup, Quantity: 2, Scale: 1, Note: "warm"}}}, moreBatches)
		sh.add(line{FoodID: ptr(milk), UnitID: ptr(cup), Quantity: 4, Parts: []Part{{RecipeID: soup, Quantity: 2, Scale: 2}}}, moreBatches)
		sh.add(line{FoodID: ptr(milk), UnitID: ptr(cup), Quantity: 1, Parts: []Part{{RecipeID: pancakes, Quantity: 1, Scale: 1}}}, moreBatches)
		if !near(item.Quantity, 7) || len(item.Parts) != 2 || !item.parts {
			t.Fatalf("item: %+v", *item)
		}
		if p := item.Parts[0]; p.RecipeID != soup || !near(p.Quantity, 2) || !near(p.Scale, 3) || p.Note != "warm" {
			t.Errorf("soup part: %+v", p)
		}
		if got := sh.recipes(); !near(got[soup], 3) || !near(got[pancakes], 1) {
			t.Errorf("recipes: %v", got)
		}
	})

	t.Run("a recipe that changed keeps the amount", func(t *testing.T) {
		sh := newSheet()
		item := sh.add(line{FoodID: ptr(milk), Quantity: 2, Parts: []Part{{RecipeID: soup, Quantity: 2, Scale: 1}}}, moreBatches)
		sh.add(line{FoodID: ptr(milk), Quantity: 3, Parts: []Part{{RecipeID: soup, Quantity: 3, Scale: 1}}}, moreBatches)
		if p := item.Parts[0]; !near(p.Scale, 2) || !near(p.Quantity, 2.5) || !near(item.Quantity, 5) {
			t.Errorf("item %v, part %+v", item.Quantity, p)
		}
	})

	t.Run("two lines of one batch add their quantities", func(t *testing.T) {
		sh := newSheet()
		item := sh.add(line{FoodID: ptr(butter), Quantity: 1, Parts: []Part{{RecipeID: soup, Quantity: 1, Scale: 1}}}, sameBatch)
		sh.add(line{FoodID: ptr(butter), Quantity: 1, Parts: []Part{{RecipeID: soup, Quantity: 1, Scale: 1}}}, sameBatch)
		if p := item.Parts[0]; !near(p.Scale, 1) || !near(p.Quantity, 2) || !near(item.Quantity, 2) {
			t.Errorf("item %v, part %+v", item.Quantity, p)
		}
	})

	t.Run("parts follow the unit of the item", func(t *testing.T) {
		sh := newSheet()
		item := sh.add(line{FoodID: ptr(butter), UnitID: ptr(gram), Quantity: 226, Parts: []Part{{RecipeID: soup, Quantity: 113, Scale: 2}}}, moreBatches)
		sh.add(line{FoodID: ptr(butter), UnitID: ptr(stick), Quantity: 1, Parts: []Part{{RecipeID: pancakes, Quantity: 1, Scale: 1}}}, moreBatches)
		if !equalID(item.UnitID, &stick) || !near(item.Quantity, 3) {
			t.Fatalf("item: %v of %v", item.Quantity, item.UnitID)
		}
		if p := item.Parts[0]; !near(p.Quantity, 1) || !near(p.Scale, 2) {
			t.Errorf("soup part in sticks: %+v", p)
		}
		sh.setUnit(item, ptr(gram))
		if p := item.Parts[0]; !near(p.Quantity, 113) {
			t.Errorf("soup part in grams: %+v", p)
		}
		// A unit that does not convert leaves the numbers.
		sh.setUnit(item, ptr(pinch))
		if p := item.Parts[0]; !near(p.Quantity, 113) || !equalID(item.UnitID, &pinch) {
			t.Errorf("soup part after a unit without a measure: %+v", p)
		}
	})
}

func TestSettle(t *testing.T) {
	sh := newSheet()
	have := sh.add(line{FoodID: ptr(milk), Quantity: 2, Parts: []Part{{RecipeID: soup, Quantity: 2, Scale: 1}}}, moreBatches)
	bought := &line{ID: id(50), Position: 7, FoodID: ptr(milk), Quantity: 2, Checked: true, Parts: []Part{{RecipeID: soup, Quantity: 2, Scale: 1}}}
	other := &line{ID: id(51), Position: 8, FoodID: ptr(butter), Quantity: 1, Checked: true}
	sh.lines = append(sh.lines, bought, other)

	if got := sh.settle(bought); got != bought || bought.gone {
		t.Fatal("a checked item merged")
	}
	if got := sh.recipes(); !near(got[soup], 1) {
		t.Errorf("recipes with a checked item: %v", got)
	}
	// Not checked any more: the same line of the recipe two times is two batches.
	bought.Checked = false
	if got := sh.settle(bought); got != have || !bought.gone {
		t.Fatal("the item did not merge")
	}
	if p := have.Parts[0]; !near(have.Quantity, 4) || !near(p.Scale, 2) || !near(p.Quantity, 2) {
		t.Errorf("item %v, part %+v", have.Quantity, p)
	}
	other.Checked = false
	if got := sh.settle(other); got != other || other.gone {
		t.Error("an item with nothing to merge with changed")
	}
}

func TestRemoveRecipe(t *testing.T) {
	build := func() (*sheet, *line, *line, *line, *line) {
		sh := newSheet()
		shared := sh.add(line{FoodID: ptr(milk), Quantity: 1}, guess)
		sh.add(line{FoodID: ptr(milk), Quantity: 6, Parts: []Part{{RecipeID: soup, Quantity: 2, Scale: 3}}}, moreBatches)
		sh.add(line{FoodID: ptr(milk), Quantity: 1, Parts: []Part{{RecipeID: pancakes, Quantity: 1, Scale: 1}}}, moreBatches)
		only := sh.add(line{FoodID: ptr(butter), Quantity: 3, Parts: []Part{{RecipeID: soup, Quantity: 1, Scale: 3}}}, moreBatches)
		salt := sh.add(line{Note: "salt", Parts: []Part{{RecipeID: soup, Scale: 3}}}, moreBatches)
		bought := &line{ID: id(60), Position: 20, Note: "stock", Checked: true, Quantity: 3, Parts: []Part{{RecipeID: soup, Quantity: 1, Scale: 3}}}
		sh.lines = append(sh.lines, bought)
		for _, l := range sh.lines {
			l.dirty, l.parts = false, false
		}
		return sh, shared, only, salt, bought
	}

	t.Run("one batch", func(t *testing.T) {
		sh, shared, only, salt, bought := build()
		sh.removeRecipe(soup, 1)
		if !near(shared.Quantity, 6) || !near(shared.Parts[0].Scale, 2) || !shared.dirty || !shared.parts {
			t.Errorf("shared item: %+v", *shared)
		}
		if !near(only.Quantity, 2) || only.gone || salt.gone || !near(salt.Parts[0].Scale, 2) {
			t.Errorf("other items: %+v %+v", *only, *salt)
		}
		if bought.dirty || !near(bought.Quantity, 3) {
			t.Errorf("a checked item changed: %+v", *bought)
		}
		if got := sh.recipes(); !near(got[soup], 2) {
			t.Errorf("recipes: %v", got)
		}
	})

	t.Run("all batches", func(t *testing.T) {
		sh, shared, only, salt, bought := build()
		sh.removeRecipe(soup, 0)
		if !near(shared.Quantity, 2) || len(shared.Parts) != 1 || shared.Parts[0].RecipeID != pancakes || shared.gone {
			t.Errorf("shared item: %+v", *shared)
		}
		if !only.gone || !salt.gone || bought.gone {
			t.Errorf("gone: %v %v %v", only.gone, salt.gone, bought.gone)
		}
		// The recipe is still on a checked item, with no batches.
		if got, ok := sh.recipes()[soup]; !ok || got != 0 {
			t.Errorf("recipes: %v", sh.recipes())
		}
	})

	t.Run("more batches than the list has", func(t *testing.T) {
		sh, shared, only, _, _ := build()
		sh.removeRecipe(soup, 50)
		if !near(shared.Quantity, 2) || !only.gone {
			t.Errorf("shared %v, only gone %v", shared.Quantity, only.gone)
		}
	})

	t.Run("a smaller amount than the recipe gave", func(t *testing.T) {
		sh, _, only, _, _ := build()
		// A person changed the amount to less than the recipe put there.
		only.Quantity = 1
		sh.removeRecipe(soup, 2)
		if only.Quantity != 0 || only.gone || !near(only.Parts[0].Scale, 1) {
			t.Errorf("item: %+v", *only)
		}
	})
}

func TestReorder(t *testing.T) {
	sh := newSheet()
	for i, pos := range []int32{0, 1, 2, 3, 4} {
		sh.lines = append(sh.lines, &line{ID: id(i + 1), Position: pos, Note: fmt.Sprint(i)})
	}
	// Three items change places, and the others stay. An unknown id is ignored.
	sh.reorder([]uuid.UUID{id(5), id(99), id(1), id(3)})
	want := map[uuid.UUID]int32{id(5): 0, id(1): 2, id(3): 4, id(2): 1, id(4): 3}
	for _, l := range sh.lines {
		if l.Position != want[l.ID] {
			t.Errorf("item %v is at %d, want %d", l.ID, l.Position, want[l.ID])
		}
		if moved := l.ID == id(5) || l.ID == id(1) || l.ID == id(3); l.dirty != moved {
			t.Errorf("item %v dirty = %v", l.ID, l.dirty)
		}
	}

	// Items with the same position get places of their own.
	sh = newSheet()
	sh.lines = []*line{{ID: id(1), Position: 3}, {ID: id(2), Position: 3}, {ID: id(3), Position: 3}}
	sh.reorder([]uuid.UUID{id(3), id(1), id(2)})
	if sh.lines[2].Position != 3 || sh.lines[0].Position != 4 || sh.lines[1].Position != 5 {
		t.Errorf("positions: %d %d %d", sh.lines[0].Position, sh.lines[1].Position, sh.lines[2].Position)
	}
}

func TestJoinNotes(t *testing.T) {
	for _, tc := range []struct{ to, from, want string }{
		{"", "", ""},
		{"chopped", "", "chopped"},
		{"", "chopped", "chopped"},
		{"chopped", "Chopped", "chopped"},
		{"chopped | ripe", "ripe | large", "chopped | ripe | large"},
		{" a |  | b ", "c", "a | b | c"},
	} {
		if got := joinNotes(tc.to, tc.from); got != tc.want {
			t.Errorf("joinNotes(%q, %q) = %q, want %q", tc.to, tc.from, got, tc.want)
		}
	}
}

func TestBookLines(t *testing.T) {
	q := func(x float64) *float64 { return &x }
	stock, onion := id(0xa3), id(0xa4)
	base := id(0xb3)
	row := func(n int, quantity *float64, unit, food *uuid.UUID, note string) rowT {
		return rowT{ID: id(0x100 + n), Quantity: quantity, UnitID: unit, FoodID: food, Note: note}
	}
	b := &book{
		byRecipe: map[uuid.UUID][]rowT{
			soup: {
				row(1, q(1), ptr(cup), ptr(milk), "warm"),
				row(2, q(0.5), ptr(cup), ptr(milk), ""),
				row(3, q(2), nil, ptr(onion), "chopped"),
				row(4, nil, nil, nil, "a pinch of salt"),
				{ID: id(0x105), OriginalText: "pepper to taste"},
				{ID: id(0x106)},
				{ID: id(0x107), Quantity: q(2), ReferencedRecipeID: ptr(base)},
				row(8, q(1), ptr(stick), ptr(butter), ""),
			},
			base: {
				row(11, q(3), ptr(cup), ptr(stock), ""),
				row(12, q(1), nil, ptr(onion), ""),
				{ID: id(0x10d), Quantity: q(1), ReferencedRecipeID: ptr(soup)},
			},
		},
		onHand: map[uuid.UUID]bool{butter: true},
	}
	find := func(lines []line, food *uuid.UUID, note string) *line {
		for i := range lines {
			if equalID(lines[i].FoodID, food) && (food != nil || lines[i].Note == note) {
				return &lines[i]
			}
		}
		return nil
	}

	t.Run("all lines", func(t *testing.T) {
		// The recipe in the recipe has the soup as a line: the walk stops at the depth limit.
		lines := b.lines(newSheet(), RecipeInput{RecipeID: soup, Scale: 2})
		got := find(lines, ptr(milk), "")
		if got == nil || got.Quantity < 3 || got.Note != "warm" || len(got.Parts) != 1 || got.Parts[0].RecipeID != soup || !near(got.Parts[0].Scale, 2) {
			t.Fatalf("milk: %+v", got)
		}
		if !near(got.Quantity, got.Parts[0].Quantity*2) {
			t.Errorf("milk: %v is not 2 batches of %v", got.Quantity, got.Parts[0].Quantity)
		}
		if find(lines, ptr(butter), "") != nil {
			t.Error("a food that the household has is on the list")
		}
		if find(lines, nil, "a pinch of salt") == nil || find(lines, nil, "pepper to taste") == nil {
			t.Error("a line without a food is not on the list")
		}
		if find(lines, ptr(stock), "") == nil {
			t.Error("the line of the recipe in the recipe is not on the list")
		}
	})

	t.Run("without the loop", func(t *testing.T) {
		b.byRecipe[base] = b.byRecipe[base][:2]
		lines := b.lines(newSheet(), RecipeInput{RecipeID: soup, Scale: 2})
		if len(lines) != 5 {
			t.Fatalf("%d items, want 5: %+v", len(lines), lines)
		}
		if got := find(lines, ptr(milk), ""); !near(got.Quantity, 3) || !near(got.Parts[0].Quantity, 1.5) {
			t.Errorf("milk: %+v", got)
		}
		// 2 in the soup and 2 times 1 in the base, for 2 batches.
		if got := find(lines, ptr(onion), ""); !near(got.Quantity, 8) || !near(got.Parts[0].Quantity, 4) || got.Note != "chopped" {
			t.Errorf("onion: %+v", got)
		}
		if got := find(lines, ptr(stock), ""); !near(got.Quantity, 12) {
			t.Errorf("stock: %+v", got)
		}
		if got := find(lines, nil, "a pinch of salt"); got.Quantity != 0 {
			t.Errorf("salt: %+v", got)
		}
	})

	t.Run("named lines", func(t *testing.T) {
		// The butter is named, so it is on the list. The line for the base
		// brings the lines of the base.
		lines := b.lines(newSheet(), RecipeInput{RecipeID: soup, IngredientIDs: []uuid.UUID{id(0x108), id(0x107)}, Scale: 1})
		if len(lines) != 3 || find(lines, ptr(butter), "") == nil || find(lines, ptr(stock), "") == nil || find(lines, ptr(milk), "") != nil {
			t.Fatalf("items: %+v", lines)
		}
		if got := find(lines, ptr(onion), ""); !near(got.Quantity, 2) {
			t.Errorf("onion from the base only: %+v", got)
		}
		// An empty set of lines gives nothing.
		if lines := b.lines(newSheet(), RecipeInput{RecipeID: soup, IngredientIDs: []uuid.UUID{}, Scale: 1}); len(lines) != 0 {
			t.Errorf("items for no lines: %+v", lines)
		}
	})
}
