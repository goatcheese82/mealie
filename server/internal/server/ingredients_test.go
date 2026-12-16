package server

import (
	"strings"
	"testing"
)

type parsedLine struct {
	Input          string
	Quantity       *float64
	Unit           *struct{ ID, Name, PluralName, Abbreviation string }
	UnitText       string
	UnitName       string
	UnitPluralName string
	Food           *struct {
		ID, Name      string
		Substitutions []struct {
			Note string
			Food *struct{ ID, Name string }
		}
	}
	FoodText      string
	Note          string
	Substitutions []struct {
		Note string
		Food *struct{ ID, Name string }
	}
	Confidence *struct{ Average, Quantity, Unit, Food, Note float64 }
}

func TestParseIngredients(t *testing.T) {
	e := newEnv(t, true)
	admin, _ := e.setup(t, "ben")
	eve := newClient(t, e.url) // another group
	eve.want(201, "POST", "/api/v1/auth/register", account("eve"), nil)

	create := func(c *client, path string, body obj) string {
		t.Helper()
		var out struct{ ID string }
		c.want(201, "POST", path, body, &out)
		return out.ID
	}
	cup := create(admin, "/api/v1/units", obj{"name": "cup", "pluralName": "cups", "abbreviation": "c"})
	create(admin, "/api/v1/units", obj{"name": "tablespoon", "pluralName": "tablespoons", "abbreviation": "tbsp", "aliases": []string{"EL"}})
	flour := create(admin, "/api/v1/foods", obj{"name": "flour"})
	egg := create(admin, "/api/v1/foods", obj{"name": "egg", "pluralName": "eggs"})
	margarine := create(admin, "/api/v1/foods", obj{"name": "margarine"})
	butter := create(admin, "/api/v1/foods", obj{"name": "butter", "aliases": []string{"Butterfett"},
		"substitutions": []obj{{"foodId": margarine}, {"note": "oil"}}})
	// Eve has a food with the same name. Ben must never get it.
	evesFlour := create(eve, "/api/v1/foods", obj{"name": "flour"})
	create(eve, "/api/v1/units", obj{"name": "glug", "pluralName": "glugs"})

	read := func(c *client, body obj, lines ...string) []parsedLine {
		t.Helper()
		body["lines"] = lines
		var out struct{ Items []parsedLine }
		c.want(200, "POST", "/api/v1/ingredients/parse", body, &out)
		if len(out.Items) != len(lines) {
			t.Fatalf("%d items for %d lines", len(out.Items), len(lines))
		}
		for i, item := range out.Items {
			if item.Input != lines[i] {
				t.Fatalf("item %d is for %q, want %q", i, item.Input, lines[i])
			}
		}
		return out.Items
	}
	parse := func(c *client, lines ...string) []parsedLine {
		t.Helper()
		return read(c, obj{"reader": "rules"}, lines...)
	}
	parseNLP := func(c *client, lines ...string) []parsedLine {
		t.Helper()
		return read(c, obj{}, lines...)
	}

	t.Run("finds the unit and the food of the group", func(t *testing.T) {
		items := parse(admin, "2 cups flour, sifted", "2 large eggs", "1½ EL Butterfett", "3 glugs olive oil", "Salt to taste", "")
		a := items[0]
		if a.Quantity == nil || *a.Quantity != 2 || a.Unit == nil || a.Unit.ID != cup || a.Unit.PluralName != "cups" ||
			a.UnitText != "cups" || a.UnitName != "cup" || a.Food == nil || a.Food.ID != flour || a.FoodText != "flour" || a.Note != "sifted" {
			t.Errorf("line 1: %+v", a)
		}
		if a.Food != nil && a.Food.Substitutions == nil {
			t.Error("a food without substitutions has null for the list")
		}
		b := items[1]
		if b.Quantity == nil || *b.Quantity != 2 || b.Unit != nil || b.UnitText != "" || b.Food == nil || b.Food.ID != egg || b.Note != "large" {
			t.Errorf("line 2: %+v", b)
		}
		// An alias of the unit and an alias of the food, with the substitutions of the food.
		c := items[2]
		if c.Quantity == nil || *c.Quantity != 1.5 || c.Unit == nil || c.Unit.Name != "tablespoon" || c.Food == nil || c.Food.ID != butter {
			t.Fatalf("line 3: %+v", c)
		}
		if subs := c.Food.Substitutions; len(subs) != 2 || subs[0].Food == nil || subs[0].Food.ID != margarine || subs[1].Note != "oil" {
			t.Errorf("line 3 substitutions: %+v", c.Food.Substitutions)
		}
		// "glug" is a unit of another group, and olive oil is not a food.
		d := items[3]
		if d.Quantity == nil || *d.Quantity != 3 || d.Unit != nil || d.Food != nil || d.FoodText != "glugs olive oil" {
			t.Errorf("line 4: %+v", d)
		}
		if f := items[4]; f.Quantity != nil || f.Food != nil || f.FoodText != "Salt" || f.Note != "to taste" {
			t.Errorf("line 5: %+v", f)
		}
		if g := items[5]; g.Quantity != nil || g.Unit != nil || g.Food != nil || g.FoodText != "" || g.Note != "" {
			t.Errorf("line 6: %+v", g)
		}
	})

	t.Run("a common unit that the group does not have", func(t *testing.T) {
		item := parse(admin, "500g flour")[0]
		if item.Quantity == nil || *item.Quantity != 500 || item.Unit != nil || item.UnitText != "g" || item.UnitName != "gram" || item.UnitPluralName != "grams" ||
			item.Food == nil || item.Food.ID != flour {
			t.Errorf("%+v", item)
		}
	})

	t.Run("each group has its own units and foods", func(t *testing.T) {
		items := parse(eve, "2 cups flour", "3 glugs butter")
		if a := items[0]; a.Unit != nil || a.UnitName != "cup" || a.Food == nil || a.Food.ID != evesFlour {
			t.Errorf("line 1: %+v", a)
		}
		if b := items[1]; b.Unit == nil || b.Unit.Name != "glug" || b.Food != nil || b.FoodText != "butter" {
			t.Errorf("line 2: %+v", b)
		}
	})

	t.Run("saves nothing", func(t *testing.T) {
		parse(admin, "2 pinches saffron")
		var units, foods struct{ Items []struct{ Name string } }
		admin.want(200, "GET", "/api/v1/units", nil, &units)
		admin.want(200, "GET", "/api/v1/foods", nil, &foods)
		if len(units.Items) != 2 || len(foods.Items) != 4 {
			t.Errorf("%d units and %d foods, want 2 and 4", len(units.Items), len(foods.Items))
		}
	})

	t.Run("limits", func(t *testing.T) {
		many := make([]string, 500)
		for i := range many {
			many[i] = "1 cup flour"
		}
		if items := parse(admin, many...); items[499].Food == nil {
			t.Errorf("line 500: %+v", items[499])
		}
		admin.want(422, "POST", "/api/v1/ingredients/parse", obj{"lines": append(many, "1 egg")}, nil)
		admin.want(422, "POST", "/api/v1/ingredients/parse", obj{"lines": []string{}}, nil)
		admin.want(422, "POST", "/api/v1/ingredients/parse", obj{}, nil)
		admin.want(422, "POST", "/api/v1/ingredients/parse", obj{"lines": []string{strings.Repeat("a", 2049)}}, nil)
		parse(admin, strings.Repeat("a", 2048))
	})

	t.Run("the nlp reader is the default", func(t *testing.T) {
		items := parseNLP(admin, "2 cups flour, sifted", "3 tablespoons (42g) butter", "1 cup butter or margarine",
			"1 cup chicken stock or vegetable broth", "500g flour", "Salt to taste", "")
		a := items[0]
		if a.Quantity == nil || *a.Quantity != 2 || a.Unit == nil || a.Unit.ID != cup || a.UnitText != "cups" ||
			a.Food == nil || a.Food.ID != flour || a.Note != "sifted" || len(a.Substitutions) != 0 {
			t.Errorf("line 1: %+v", a)
		}
		if c := a.Confidence; c == nil || c.Average < 0.9 || c.Quantity < 0.9 || c.Unit < 0.9 || c.Food < 0.9 || c.Note < 0.9 {
			t.Errorf("line 1 confidence: %+v", a.Confidence)
		}
		// The other measure of the butter goes to the note.
		b := items[1]
		if b.Quantity == nil || *b.Quantity != 3 || b.Unit == nil || b.Unit.Name != "tablespoon" || b.Food == nil || b.Food.ID != butter || b.Note != "(42 g)" {
			t.Errorf("line 2: %+v", b)
		}
		// An alternative that is a food of the group is a substitution with the food.
		c := items[2]
		if c.Food == nil || c.Food.ID != butter || len(c.Substitutions) != 1 || c.Substitutions[0].Food == nil || c.Substitutions[0].Food.ID != margarine {
			t.Errorf("line 3: %+v", c)
		}
		// One that is not is a note.
		d := items[3]
		if d.Food != nil || d.FoodText != "chicken stock" || len(d.Substitutions) != 1 || d.Substitutions[0].Food != nil || d.Substitutions[0].Note != "vegetable broth" {
			t.Errorf("line 4: %+v", d)
		}
		// pint's name for a common unit that the group does not have.
		if f := items[4]; f.Quantity == nil || *f.Quantity != 500 || f.Unit != nil || f.UnitText != "g" || f.UnitName != "gram" || f.Food == nil || f.Food.ID != flour {
			t.Errorf("line 5: %+v", f)
		}
		if g := items[5]; g.Quantity != nil || g.Unit != nil || g.FoodText != "Salt" || g.Note != "to taste" {
			t.Errorf("line 6: %+v", g)
		}
		if h := items[6]; h.Quantity != nil || h.FoodText != "" || h.Note != "" || h.Confidence != nil || h.Substitutions == nil {
			t.Errorf("line 7: %+v", h)
		}
		// The rules give no confidence and no alternatives.
		if r := parse(admin, "1 cup butter or margarine")[0]; r.Confidence != nil || r.Substitutions == nil || len(r.Substitutions) != 0 {
			t.Errorf("rules: %+v", r)
		}
	})

	t.Run("the nlp reader knows the units of the group", func(t *testing.T) {
		// "glugs" is a unit of Eve's group only.
		if a := parseNLP(eve, "3 glugs butter")[0]; a.Unit == nil || a.Unit.Name != "glug" || a.UnitText != "glugs" || a.FoodText != "butter" {
			t.Errorf("eve: %+v", a)
		}
		if a := parseNLP(admin, "3 glugs butter")[0]; a.Unit != nil {
			t.Errorf("ben: %+v", a)
		}
		parseNLP(admin, strings.Repeat("a", 2048))
	})

	t.Run("needs a login", func(t *testing.T) {
		newClient(t, e.url).want(401, "POST", "/api/v1/ingredients/parse", obj{"lines": []string{"1 egg"}}, nil)
	})
}
