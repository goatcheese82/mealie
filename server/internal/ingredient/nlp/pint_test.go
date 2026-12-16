package nlp

import "testing"

// The answers are what pint 0.26 gives for each unit, through the
// library's convert_to_pint_unit.
func TestConvertToPintUnit(t *testing.T) {
	tb, err := loadTables()
	if err != nil {
		t.Fatal(err)
	}
	for in, want := range map[string]string{
		"cup tablespoon": "cup * tablespoon", "tablespoon cup": "cup * tablespoon", "heaping tablespoon": "heaping tablespoon",
		"tbsp": "tablespoon", "Tbsp": "tablespoon", "kg": "kilogram", "ml": "milliliter", "cups": "cup", "oz.": "oz.",
		"%": "percent", "x": "x", "in": "inch", "fl oz": "fluid_ounce", "fluid ounce": "fluid_ounce", "cup cup": "cup ** 2",
		"2": "dimensionless", "pinch": "pinch", "can": "can", "g": "gram", "lb": "pound", "L": "liter", "l": "liter",
		"clove": "clove", "kilo": "kilo", "teaspoons": "teaspoon", "Grams": "gram",
		"count per pound": "count / pound", "pound per cup per gram": "pound / cup / gram", "cup pound per gram": "cup * pound / gram",
		"per cup": "per cup", "cups per": "cups per", "gram per gram": "dimensionless",
	} {
		if got, _ := tb.convertToPintUnit(in, "us_customary"); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}
