package seed

import (
	"embed"
	"strings"
	"testing"
)

var _ embed.FS = data

func TestEveryLocaleLoads(t *testing.T) {
	entries, err := data.ReadDir("data/foods")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(locales) {
		t.Fatalf("%d food files, %d locales", len(entries), len(locales))
	}
	for _, e := range entries {
		code := strings.TrimSuffix(e.Name(), ".json")
		if !HasLocale(code) {
			t.Errorf("file %s has no locale entry", e.Name())
		}
	}
	for _, loc := range Locales() {
		units, err := Units(loc.Code)
		if err != nil {
			t.Fatalf("%s units: %v", loc.Code, err)
		}
		if len(units) < 20 {
			t.Errorf("%s: only %d units", loc.Code, len(units))
		}
		labels, foods, err := Foods(loc.Code)
		if err != nil {
			t.Fatalf("%s foods: %v", loc.Code, err)
		}
		if len(labels) < 10 || len(foods) < 300 {
			t.Errorf("%s: %d labels, %d foods", loc.Code, len(labels), len(foods))
		}
		seen := map[string]bool{}
		for _, f := range foods {
			if seen[f.Name] {
				t.Errorf("%s: duplicate food %q", loc.Code, f.Name)
			}
			seen[f.Name] = true
			if loc.neverPluralFoods && f.PluralName != "" {
				t.Errorf("%s: food %q has a plural", loc.Code, f.Name)
			}
		}
	}
}

func TestSourceLocaleUnits(t *testing.T) {
	units, err := Units(SourceLocale)
	if err != nil {
		t.Fatal(err)
	}
	if units[0].Name != "teaspoon" {
		t.Fatalf("first unit %q: file order is lost", units[0].Name)
	}
	byName := map[string]Unit{}
	for _, u := range units {
		byName[u.Name] = u
	}
	if u := byName["pound"]; u.PluralName != "pounds" || u.Abbreviation != "lb" || u.PluralAbbreviation != "lbs" || u.StandardUnit != "pound" {
		t.Errorf("pound: %+v", u)
	}
	if u := byName["tablespoon"]; u.StandardQuantity != 0.5 || u.StandardUnit != "fluid_ounce" {
		t.Errorf("tablespoon: %+v", u)
	}
	if u := byName["pinch"]; u.StandardUnit != "" || u.StandardQuantity != 0 {
		t.Errorf("pinch: %+v", u)
	}
}

func TestSourceLocaleFoods(t *testing.T) {
	labels, foods, err := Foods(SourceLocale)
	if err != nil {
		t.Fatal(err)
	}
	if labels[0] != "Produce" {
		t.Fatalf("first label %q", labels[0])
	}
	for _, f := range foods {
		switch f.Name {
		case "onion":
			if f.PluralName != "onions" || f.LabelName != "Produce" {
				t.Errorf("onion: %+v", f)
			}
		case "garlic":
			if f.PluralName != "" {
				t.Errorf("garlic: %+v", f)
			}
		}
	}
}

func TestResolvePlural(t *testing.T) {
	cases := []struct{ srcS, srcP, s, p, want string }{
		{"onion", "onions", "onion", "onions", "onions"}, // not translated at all
		{"onion", "onions", "Zwiebel", "Zwiebeln", "Zwiebeln"},
		{"onion", "onions", "Zwiebel", "onions", ""},  // plural left in English
		{"onion", "onions", "Zwiebel", "Zwiebel", ""}, // singular repeated
		{"garlic", "", "Knoblauch", "", ""},
	}
	for _, c := range cases {
		if got := resolvePlural(c.srcS, c.srcP, c.s, c.p); got != c.want {
			t.Errorf("resolvePlural(%q,%q,%q,%q) = %q, want %q", c.srcS, c.srcP, c.s, c.p, got, c.want)
		}
	}
}

func TestStandardFor(t *testing.T) {
	if std, ok := StandardFor("Tbsp"); !ok || std.Unit != "fluid_ounce" || std.Quantity != 0.5 {
		t.Errorf("Tbsp: %+v %v", std, ok)
	}
	if std, ok := StandardFor("nonsense", "Kilogramm"); !ok || std.Unit != "kilogram" {
		t.Errorf("Kilogramm: %+v %v", std, ok)
	}
	if _, ok := StandardFor("pinch"); ok {
		t.Error("pinch has no standard")
	}
}
