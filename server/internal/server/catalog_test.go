package server

import (
	"fmt"
	"net/url"
	"testing"
)

type page[T any] struct {
	Items      []T
	NextCursor string
}

type named struct {
	ID, Name, Slug string
	OnHand         bool
}

func names[T interface{ name() string }](items []T) []string {
	out := []string{}
	for _, i := range items {
		out = append(out, i.name())
	}
	return out
}

func (n named) name() string { return n.Name }

func eq(a, b []string) bool { return fmt.Sprint(a) == fmt.Sprint(b) }

func TestCatalog(t *testing.T) {
	e := newEnv(t, true)
	admin, _ := e.setup(t, "ben")
	ann, _ := e.join(t, admin, "ann") // same household, no organize permission

	// A member of another household in the same group.
	var other struct{ ID string }
	admin.want(201, "POST", "/api/v1/groups/self/households", map[string]string{"name": "Joneses"}, &other)
	joe := e.otherHousehold(t, admin, other.ID, "joe")

	// A user in another group (open signup makes a new group).
	eve := newClient(t, e.url)
	eve.want(201, "POST", "/api/v1/auth/register", account("eve"), nil)

	t.Run("organizers", func(t *testing.T) {
		for _, kind := range []string{"tags", "categories", "tools"} {
			base := "/api/v1/" + kind
			var a, b, c named
			admin.want(201, "POST", base, map[string]string{"name": " Quick Dinner "}, &a)
			if a.Name != "Quick Dinner" || a.Slug != "quick-dinner" {
				t.Fatalf("%s: %+v", kind, a)
			}
			admin.want(409, "POST", base, map[string]string{"name": "quick dinner"}, nil)
			admin.want(201, "POST", base, map[string]string{"name": "Éclair"}, &b)
			admin.want(201, "POST", base, map[string]string{"name": "Dinner party"}, &c)
			ann.want(403, "POST", base, map[string]string{"name": "Nope"}, nil)
			ann.want(403, "PUT", base+"/"+a.ID, map[string]string{"name": "Nope"}, nil)
			ann.want(403, "DELETE", base+"/"+a.ID, nil, nil)

			var list page[named]
			ann.want(200, "GET", base, nil, &list)
			if got := names(list.Items); !eq(got, []string{"Dinner party", "Éclair", "Quick Dinner"}) {
				t.Fatalf("%s order: %v", kind, got)
			}
			// Search ignores case and accents, and puts prefix matches first.
			ann.want(200, "GET", base+"?q=eclair", nil, &list)
			if got := names(list.Items); !eq(got, []string{"Éclair"}) {
				t.Fatalf("%s search: %v", kind, got)
			}
			ann.want(200, "GET", base+"?q=dinner", nil, &list)
			if got := names(list.Items); !eq(got, []string{"Dinner party", "Quick Dinner"}) {
				t.Fatalf("%s rank: %v", kind, got)
			}
			ann.want(200, "GET", base+"?q="+url.QueryEscape("100%"), nil, &list)
			if len(list.Items) != 0 {
				t.Fatalf("%s: %% matched %v", kind, names(list.Items))
			}

			// Pages of one item walk the whole list in order.
			var walked []string
			cursor := ""
			for i := 0; i < 5; i++ {
				var pg page[named]
				ann.want(200, "GET", base+"?limit=1&cursor="+url.QueryEscape(cursor), nil, &pg)
				walked = append(walked, names(pg.Items)...)
				if cursor = pg.NextCursor; cursor == "" {
					break
				}
			}
			if !eq(walked, []string{"Dinner party", "Éclair", "Quick Dinner"}) {
				t.Fatalf("%s pages: %v", kind, walked)
			}
			ann.want(422, "GET", base+"?cursor=garbage", nil, nil)

			var renamed named
			admin.want(200, "PUT", base+"/"+a.ID, map[string]string{"name": "Fast dinner"}, &renamed)
			if renamed.Slug != "fast-dinner" {
				t.Fatalf("%s rename: %+v", kind, renamed)
			}
			admin.want(409, "PUT", base+"/"+a.ID, map[string]string{"name": "Eclair"}, nil)

			// Another group sees nothing and cannot touch these.
			eve.want(200, "GET", base, nil, &list)
			if len(list.Items) != 0 {
				t.Fatalf("%s: other group sees %v", kind, names(list.Items))
			}
			eve.want(404, "GET", base+"/"+a.ID, nil, nil)
			eve.want(404, "PUT", base+"/"+a.ID, map[string]string{"name": "Mine"}, nil)
			eve.want(404, "DELETE", base+"/"+a.ID, nil, nil)
			// The same name is free in another group.
			eve.want(201, "POST", base, map[string]string{"name": "Éclair"}, nil)

			admin.want(204, "DELETE", base+"/"+c.ID, nil, nil)
			admin.want(404, "GET", base+"/"+c.ID, nil, nil)
			admin.want(404, "DELETE", base+"/"+c.ID, nil, nil)
		}
	})

	t.Run("tools on hand is per household", func(t *testing.T) {
		var tool named
		admin.want(201, "POST", "/api/v1/tools", map[string]string{"name": "Wok"}, &tool)
		ann.want(200, "PUT", "/api/v1/tools/"+tool.ID+"/on-hand", map[string]bool{"onHand": true}, &tool)
		if !tool.OnHand {
			t.Fatal("not on hand after set")
		}
		admin.want(200, "GET", "/api/v1/tools/"+tool.ID, nil, &tool)
		if !tool.OnHand {
			t.Fatal("same household does not see it")
		}
		joe.want(200, "GET", "/api/v1/tools/"+tool.ID, nil, &tool)
		if tool.OnHand {
			t.Fatal("other household sees it on hand")
		}
		var list page[named]
		admin.want(200, "GET", "/api/v1/tools?q=wok", nil, &list)
		if len(list.Items) != 1 || !list.Items[0].OnHand {
			t.Fatalf("list: %+v", list.Items)
		}
		eve.want(404, "PUT", "/api/v1/tools/"+tool.ID+"/on-hand", map[string]bool{"onHand": true}, nil)
		ann.want(200, "PUT", "/api/v1/tools/"+tool.ID+"/on-hand", map[string]bool{"onHand": false}, &tool)
		if tool.OnHand {
			t.Fatal("still on hand after unset")
		}
	})

	type label struct{ ID, Name, Color string }
	var dairy label

	t.Run("labels", func(t *testing.T) {
		admin.want(201, "POST", "/api/v1/labels", map[string]string{"name": "Dairy"}, &dairy)
		if dairy.Color != "#959595" {
			t.Fatalf("default color: %+v", dairy)
		}
		admin.want(409, "POST", "/api/v1/labels", map[string]string{"name": "Dairy"}, nil)
		admin.want(422, "POST", "/api/v1/labels", map[string]string{"name": "Bad", "color": "red"}, nil)
		admin.want(200, "PUT", "/api/v1/labels/"+dairy.ID, map[string]string{"name": "Dairy", "color": "#3366FF"}, &dairy)
		if dairy.Color != "#3366FF" {
			t.Fatalf("color: %+v", dairy)
		}
		ann.want(403, "POST", "/api/v1/labels", map[string]string{"name": "Nope"}, nil)
		eve.want(404, "GET", "/api/v1/labels/"+dairy.ID, nil, nil)
	})

	type unit struct {
		ID, Name, PluralName, Abbreviation string
		Fraction                           bool
		Aliases                            []string
		StandardQuantity                   *float64
		StandardUnit                       *string
	}

	t.Run("units", func(t *testing.T) {
		var tbsp unit
		admin.want(201, "POST", "/api/v1/units", map[string]any{
			"name": "tablespoon", "pluralName": "tablespoons", "abbreviation": "tbsp", "aliases": []string{" T ", "t", ""},
		}, &tbsp)
		if !tbsp.Fraction || !eq(tbsp.Aliases, []string{"T"}) {
			t.Fatalf("defaults: %+v", tbsp)
		}
		if tbsp.StandardUnit == nil || *tbsp.StandardUnit != "fluid_ounce" || *tbsp.StandardQuantity != 0.5 {
			t.Fatalf("standard not filled: %+v", tbsp)
		}
		admin.want(409, "POST", "/api/v1/units", map[string]any{"name": "tablespoon"}, nil)
		admin.want(422, "POST", "/api/v1/units", map[string]any{"name": "half", "standardQuantity": 2}, nil)
		admin.want(422, "POST", "/api/v1/units", map[string]any{"name": "bad", "standardQuantity": 2, "standardUnit": "furlong"}, nil)
		ann.want(403, "POST", "/api/v1/units", map[string]any{"name": "nope"}, nil)

		var pinch unit
		admin.want(201, "POST", "/api/v1/units", map[string]any{"name": "pinch", "fraction": false}, &pinch)
		if pinch.Fraction || pinch.StandardUnit != nil || pinch.Aliases == nil {
			t.Fatalf("pinch: %+v", pinch)
		}
		// A replace without a standard clears it.
		var replaced unit
		admin.want(200, "PUT", "/api/v1/units/"+tbsp.ID, map[string]any{"name": "tablespoon", "abbreviation": "tbsp"}, &replaced)
		if replaced.StandardUnit != nil || replaced.PluralName != "" {
			t.Fatalf("replace: %+v", replaced)
		}
		var list page[unit]
		ann.want(200, "GET", "/api/v1/units?q=TBSP", nil, &list)
		if len(list.Items) != 1 || list.Items[0].Name != "tablespoon" {
			t.Fatalf("abbreviation search: %+v", list.Items)
		}
		eve.want(404, "GET", "/api/v1/units/"+tbsp.ID, nil, nil)
		admin.want(204, "DELETE", "/api/v1/units/"+pinch.ID, nil, nil)
	})

	type food struct {
		ID, Name, PluralName string
		LabelID              *string
		Aliases              []string
		Extras               map[string]any
		OnHand               bool
	}

	t.Run("foods", func(t *testing.T) {
		var milk food
		admin.want(201, "POST", "/api/v1/foods", map[string]any{
			"name": "milk", "labelId": dairy.ID, "aliases": []string{"moo juice"}, "extras": map[string]any{"barcode": "123"},
		}, &milk)
		if milk.LabelID == nil || *milk.LabelID != dairy.ID || milk.Extras["barcode"] != "123" {
			t.Fatalf("milk: %+v", milk)
		}
		admin.want(409, "POST", "/api/v1/foods", map[string]any{"name": "milk"}, nil)
		ann.want(403, "POST", "/api/v1/foods", map[string]any{"name": "nope"}, nil)

		var list page[food]
		ann.want(200, "GET", "/api/v1/foods?q=moo", nil, &list)
		if len(list.Items) != 1 {
			t.Fatalf("alias search: %+v", list.Items)
		}
		var egg food
		admin.want(201, "POST", "/api/v1/foods", map[string]any{"name": "egg", "pluralName": "eggs"}, &egg)
		if egg.Extras == nil || egg.Aliases == nil {
			t.Fatalf("egg lists are null: %+v", egg)
		}
		ann.want(200, "GET", "/api/v1/foods?labelId="+dairy.ID, nil, &list)
		if len(list.Items) != 1 || list.Items[0].Name != "milk" {
			t.Fatalf("label filter: %+v", list.Items)
		}

		ann.want(200, "PUT", "/api/v1/foods/"+milk.ID+"/on-hand", map[string]bool{"onHand": true}, &milk)
		joe.want(200, "GET", "/api/v1/foods/"+milk.ID, nil, &egg)
		if !milk.OnHand || egg.OnHand {
			t.Fatalf("on hand: ours %v, other household %v", milk.OnHand, egg.OnHand)
		}
		// A replace keeps the on-hand flag.
		admin.want(200, "PUT", "/api/v1/foods/"+milk.ID, map[string]any{"name": "whole milk", "labelId": dairy.ID}, &milk)
		if milk.Name != "whole milk" || !milk.OnHand || len(milk.Aliases) != 0 {
			t.Fatalf("replace: %+v", milk)
		}
		eve.want(404, "GET", "/api/v1/foods/"+milk.ID, nil, nil)
		eve.want(404, "PUT", "/api/v1/foods/"+milk.ID+"/on-hand", map[string]bool{"onHand": true}, nil)

		// Deleting the label leaves the food without one.
		admin.want(204, "DELETE", "/api/v1/labels/"+dairy.ID, nil, nil)
		admin.want(200, "GET", "/api/v1/foods/"+milk.ID, nil, &milk)
		var raw map[string]any
		admin.want(200, "GET", "/api/v1/foods/"+milk.ID, nil, &raw)
		if _, has := raw["labelId"]; has {
			t.Fatalf("label still set: %v", raw)
		}
	})

	t.Run("cross-group label is refused", func(t *testing.T) {
		// Eve manages her own group, so she can make a label there.
		var theirs label
		eve.want(201, "POST", "/api/v1/labels", map[string]string{"name": "Theirs"}, &theirs)
		admin.want(422, "POST", "/api/v1/foods", map[string]any{"name": "smuggled", "labelId": theirs.ID}, nil)
	})

	t.Run("seeds", func(t *testing.T) {
		var locales []struct{ Code, Name string }
		ann.want(200, "GET", "/api/v1/seeds/locales", nil, &locales)
		if len(locales) != 42 {
			t.Fatalf("%d locales", len(locales))
		}
		ann.want(403, "POST", "/api/v1/seeds/units", map[string]string{"locale": "en-US"}, nil)
		admin.want(422, "POST", "/api/v1/seeds/units", map[string]string{"locale": "xx-XX"}, nil)

		var units struct{ Units int }
		admin.want(200, "POST", "/api/v1/seeds/units", map[string]string{"locale": "en-US"}, &units)
		// "tablespoon" exists from the units test, so it is skipped.
		if units.Units != 29 {
			t.Fatalf("seeded %d units", units.Units)
		}
		admin.want(200, "POST", "/api/v1/seeds/units", map[string]string{"locale": "en-US"}, &units)
		if units.Units != 0 {
			t.Fatalf("second run seeded %d units", units.Units)
		}
		var list page[unit]
		admin.want(200, "GET", "/api/v1/units?q=cup", nil, &list)
		if len(list.Items) != 1 || list.Items[0].StandardUnit == nil || *list.Items[0].StandardUnit != "cup" {
			t.Fatalf("cup: %+v", list.Items)
		}

		var foods struct{ Labels, Foods int }
		admin.want(200, "POST", "/api/v1/seeds/foods", map[string]string{"locale": "en-US"}, &foods)
		if foods.Labels < 10 || foods.Foods < 300 {
			t.Fatalf("seeded %+v", foods)
		}
		first := foods
		admin.want(200, "POST", "/api/v1/seeds/foods", map[string]string{"locale": "en-US"}, &foods)
		if foods.Labels != 0 || foods.Foods != 0 {
			t.Fatalf("second run seeded %+v", foods)
		}
		admin.want(200, "POST", "/api/v1/seeds/foods", map[string]string{"locale": "de-DE"}, &foods)
		if foods.Foods == 0 || foods.Foods > first.Foods+5 {
			t.Fatalf("german run seeded %+v", foods)
		}

		var onions page[food]
		admin.want(200, "GET", "/api/v1/foods?q=onion", nil, &onions)
		if len(onions.Items) < 3 || onions.Items[0].Name != "onion" || onions.Items[0].LabelID == nil {
			t.Fatalf("onion search: %+v", onions.Items)
		}
		// The whole list pages without repeats.
		seen := map[string]bool{}
		cursor := ""
		for {
			var pg page[food]
			admin.want(200, "GET", "/api/v1/foods?limit=200&cursor="+url.QueryEscape(cursor), nil, &pg)
			for _, f := range pg.Items {
				if seen[f.ID] {
					t.Fatalf("food %q repeats", f.Name)
				}
				seen[f.ID] = true
			}
			if cursor = pg.NextCursor; cursor == "" {
				break
			}
		}
		if len(seen) < first.Foods {
			t.Fatalf("paged %d foods, seeded %d", len(seen), first.Foods)
		}
		// Seeds stay in the group.
		var theirs page[food]
		eve.want(200, "GET", "/api/v1/foods", nil, &theirs)
		if len(theirs.Items) != 0 {
			t.Fatalf("other group has %d foods", len(theirs.Items))
		}
	})
}
