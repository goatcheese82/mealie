package shopping

import "testing"

func TestFormatQuantity(t *testing.T) {
	for _, c := range []struct {
		quantity float64
		fraction bool
		want     string
	}{
		{0, true, ""},
		{1.5, true, "1 ½"},
		{0.5, true, "½"},
		{2, true, "2"},
		{0.333, true, "⅓"},
		{0.999, true, "1"},
		{0.7, true, "7/10"},
		{0.05, true, "< 1/10"},
		{1.5, false, "1.5"},
		{250, false, "250"},
		{1234.5, false, "1230"},
		{0.0001, false, "< 0.001"},
	} {
		if got := FormatQuantity(c.quantity, c.fraction); got != c.want {
			t.Errorf("FormatQuantity(%v, %v) = %q, want %q", c.quantity, c.fraction, got, c.want)
		}
	}
}

func TestItemText(t *testing.T) {
	cup := &Unit{Name: "cup", PluralName: "cups", Abbreviation: "c", Fraction: true}
	gram := &Unit{Name: "gram", PluralName: "grams", Abbreviation: "g", UseAbbreviation: true}
	onion := &Food{Name: "onion", PluralName: "onions"}
	for _, c := range []struct {
		item Item
		want string
	}{
		{Item{Quantity: 1.5, Unit: cup, Food: &Food{Name: "flour"}, Note: "sifted"}, "1 ½ cups flour, sifted"},
		{Item{Quantity: 1, Unit: cup, Food: onion}, "1 cup onion"},
		{Item{Quantity: 0.5, Unit: cup, Food: onion}, "½ cup onion"},
		{Item{Quantity: 1, Food: onion}, "1 onion"},
		{Item{Quantity: 3, Food: onion}, "3 onions"},
		{Item{Food: onion}, "onions"},
		{Item{Quantity: 3, Food: &Food{Name: "garlic"}}, "3 garlic"},
		{Item{Quantity: 250, Unit: gram, Food: onion}, "250 g onion"},
		{Item{Quantity: 0.5, Unit: gram, Food: onion}, "0.5 g onion"},
		{Item{Unit: cup, Food: onion}, "onions"},
		// Without a food, the note is the name.
		{Item{Quantity: 2, Note: "paper towels"}, "2 paper towels"},
		{Item{Quantity: 2, Unit: cup, Note: " oat milk "}, "2 cups oat milk"},
		{Item{Note: "a pinch of saffron"}, "a pinch of saffron"},
		{Item{Food: onion, Note: "red"}, "onions, red"},
		{Item{}, ""},
	} {
		if got := c.item.Text(); got != c.want {
			t.Errorf("Text(%+v) = %q, want %q", c.item, got, c.want)
		}
	}
}
