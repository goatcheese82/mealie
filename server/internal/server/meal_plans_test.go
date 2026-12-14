package server

import (
	"slices"
	"strings"
	"testing"
)

type planEntry struct {
	ID          string
	Day         string
	WholeWeek   bool
	EntryType   string
	Position    int
	Title       string
	Note        string
	Recipe      *recipeRef
	RecipeScale float64
	CreatedBy   string
}

type planRule struct {
	ID, Weekday, EntryType, Filter string
}

func TestMealPlans(t *testing.T) {
	e := newEnv(t, true)
	admin, adminMe := e.setup(t, "ben")
	ann, _ := e.join(t, admin, "ann") // the same household
	eve := newClient(t, e.url)        // another group
	eve.want(201, "POST", "/api/v1/auth/register", account("eve"), nil)
	var other struct{ ID string }
	admin.want(201, "POST", "/api/v1/groups/self/households", obj{"name": "Neighbors"}, &other)
	joe := e.otherHousehold(t, admin, other.ID, "joe") // the same group, another household
	anon := newClient(t, e.url)

	create := func(c *client, path string, body obj) string {
		t.Helper()
		var out struct{ ID string }
		c.want(201, "POST", path, body, &out)
		return out.ID
	}
	quick := create(admin, "/api/v1/tags", obj{"name": "Quick"})
	sweet := create(admin, "/api/v1/tags", obj{"name": "Sweet"})
	soup := create(admin, "/api/v1/recipes", obj{"name": "Tomato soup", "tagIds": []string{quick}})
	stew := create(admin, "/api/v1/recipes", obj{"name": "Bean stew"})
	cake := create(admin, "/api/v1/recipes", obj{"name": "Lemon cake", "tagIds": []string{sweet}})
	joesPie := create(joe, "/api/v1/recipes", obj{"name": "Joe's pie", "tagIds": []string{sweet}})
	evesRecipe := create(eve, "/api/v1/recipes", obj{"name": "Eve's salad"})

	// 2026-12-14 is a Monday.
	const monday, tuesday, sunday, nextMonday = "2026-12-14", "2026-12-15", "2026-12-20", "2026-12-21"
	entries := "/api/v1/meal-plan/entries"
	list := func(c *client, from, to string) []planEntry {
		t.Helper()
		var out struct{ Items []planEntry }
		c.want(200, "GET", entries+"?from="+from+"&to="+to, nil, &out)
		return out.Items
	}
	// names gives the entries of a list as text, in their order.
	names := func(items []planEntry) string {
		var parts []string
		for _, it := range items {
			name := it.Title
			if it.Recipe != nil {
				name = it.Recipe.Name
			}
			parts = append(parts, name)
		}
		return strings.Join(parts, ", ")
	}
	add := func(c *client, body obj) planEntry {
		t.Helper()
		var out planEntry
		c.want(201, "POST", entries, body, &out)
		return out
	}

	t.Run("sign-in is necessary", func(t *testing.T) {
		anon.want(401, "GET", entries+"?from="+monday+"&to="+sunday, nil, nil)
		anon.want(401, "POST", entries, obj{"day": monday, "entryType": "dinner", "title": "x"}, nil)
		anon.want(401, "GET", "/api/v1/meal-plan/rules", nil, nil)
	})

	var dinner, leftovers, breakfast planEntry
	t.Run("entries", func(t *testing.T) {
		if got := list(admin, monday, sunday); len(got) != 0 {
			t.Fatalf("a new plan has %d entries", len(got))
		}
		dinner = add(admin, obj{"day": monday, "entryType": "dinner", "recipeId": soup, "recipeScale": 2, "note": " for the guests "})
		if dinner.Recipe == nil || dinner.Recipe.Name != "Tomato soup" || dinner.RecipeScale != 2 || dinner.Note != "for the guests" ||
			dinner.Day != monday || dinner.WholeWeek || dinner.Position != 0 || dinner.CreatedBy != adminMe.ID {
			t.Errorf("dinner: %+v", dinner)
		}
		// Another person of the household adds an entry with only a title.
		leftovers = add(ann, obj{"day": monday, "entryType": "dinner", "title": "Leftovers"})
		if leftovers.Recipe != nil || leftovers.Title != "Leftovers" || leftovers.RecipeScale != 1 || leftovers.Position != 1 {
			t.Errorf("leftovers: %+v", leftovers)
		}
		// Breakfast comes before dinner, and dessert after it.
		breakfast = add(admin, obj{"day": monday, "entryType": "breakfast", "title": "Porridge"})
		add(admin, obj{"day": monday, "entryType": "dessert", "recipeId": cake})
		// A recipe of another household of the group is correct.
		add(admin, obj{"day": tuesday, "entryType": "lunch", "recipeId": joesPie})
		got := list(ann, monday, sunday)
		if names(got) != "Porridge, Tomato soup, Leftovers, Lemon cake, Joe's pie" {
			t.Errorf("the week: %s", names(got))
		}
		for i, it := range got[:4] {
			if it.Position != i {
				t.Errorf("%s has position %d, want %d", names(got[i:i+1]), it.Position, i)
			}
		}
		if got := list(admin, tuesday, tuesday); names(got) != "Joe's pie" {
			t.Errorf("one day: %s", names(got))
		}
		var one planEntry
		ann.want(200, "GET", entries+"/"+dinner.ID, nil, &one)
		if one.Recipe == nil || one.Recipe.ID != soup {
			t.Errorf("get: %+v", one)
		}
	})

	t.Run("an entry that is not valid", func(t *testing.T) {
		for name, body := range map[string]obj{
			"no recipe and no title": {"day": monday, "entryType": "dinner"},
			"a title of spaces":      {"day": monday, "entryType": "dinner", "title": "   "},
			"an unknown type":        {"day": monday, "entryType": "brunch", "title": "x"},
			"a day that is no day":   {"day": "2026-02-30", "entryType": "dinner", "title": "x"},
			"a day with a time":      {"day": "2026-12-14T00:00:00Z", "entryType": "dinner", "title": "x"},
			"scale 0 is not sent":    {"day": monday, "entryType": "dinner", "title": "x", "recipeScale": -1},
			"an unknown recipe":      {"day": monday, "entryType": "dinner", "recipeId": "018f0000-0000-7000-8000-00000000dead"},
			"a recipe of a group":    {"day": monday, "entryType": "dinner", "recipeId": evesRecipe},
		} {
			if got := admin.call("POST", entries, body, nil); got != 422 {
				t.Errorf("%s: status %d, want 422", name, got)
			}
		}
		admin.want(422, "GET", entries+"?from="+sunday+"&to="+monday, nil, nil)
		admin.want(422, "GET", entries+"?from=2026-01-01&to=2027-06-01", nil, nil)
		admin.want(422, "GET", entries+"?from="+monday, nil, nil)
		admin.want(422, "GET", entries+"?from=yesterday&to="+monday, nil, nil)
	})

	t.Run("other households and groups do not see the plan", func(t *testing.T) {
		for _, c := range []*client{joe, eve} {
			if got := list(c, monday, sunday); len(got) != 0 {
				t.Errorf("another household sees %d entries", len(got))
			}
			c.want(404, "GET", entries+"/"+dinner.ID, nil, nil)
			c.want(404, "PUT", entries+"/"+dinner.ID, obj{"day": monday, "entryType": "dinner", "title": "mine"}, nil)
			c.want(404, "DELETE", entries+"/"+dinner.ID, nil, nil)
			c.want(409, "PUT", "/api/v1/meal-plan/order", obj{"lists": []obj{{"day": monday, "entryIds": []string{dinner.ID}}}}, nil)
		}
		// Joe's own plan is another plan.
		add(joe, obj{"day": monday, "entryType": "dinner", "title": "Joe's dinner"})
		if got := list(admin, monday, monday); strings.Contains(names(got), "Joe's dinner") {
			t.Errorf("the plan has an entry of another household: %s", names(got))
		}
	})

	t.Run("change an entry", func(t *testing.T) {
		// The same day: the entry keeps its place.
		var out planEntry
		ann.want(200, "PUT", entries+"/"+leftovers.ID, obj{"day": monday, "entryType": "lunch", "title": "Leftovers", "note": "from Sunday"}, &out)
		if out.EntryType != "lunch" || out.Note != "from Sunday" || out.Position != 2 {
			t.Errorf("changed in place: %+v", out)
		}
		// Another day: a place as a new entry gets, and the old list closes its gap.
		admin.want(200, "PUT", entries+"/"+breakfast.ID, obj{"day": tuesday, "entryType": "breakfast", "title": "Porridge"}, &out)
		if out.Day != tuesday || out.Position != 0 {
			t.Errorf("moved: %+v", out)
		}
		got := list(admin, monday, tuesday)
		if names(got) != "Tomato soup, Leftovers, Lemon cake, Porridge, Joe's pie" {
			t.Errorf("after the move: %s", names(got))
		}
		for i, want := range []int{0, 1, 2, 0, 1} {
			if got[i].Position != want {
				t.Errorf("%s has position %d, want %d", names(got[i:i+1]), got[i].Position, want)
			}
		}
		admin.want(422, "PUT", entries+"/"+breakfast.ID, obj{"day": tuesday, "entryType": "breakfast"}, nil)
		admin.want(404, "PUT", entries+"/018f0000-0000-7000-8000-00000000dead", obj{"day": tuesday, "entryType": "breakfast", "title": "x"}, nil)
	})

	var weekly planEntry
	t.Run("an entry for a week", func(t *testing.T) {
		weekly = add(admin, obj{"day": monday, "wholeWeek": true, "entryType": "dinner", "recipeId": stew})
		if !weekly.WholeWeek || weekly.Day != monday || weekly.Position != 0 {
			t.Errorf("weekly: %+v", weekly)
		}
		// Each day of the week has it, and it is before the entries of its first day.
		if got := list(admin, monday, sunday); names(got[:1]) != "Bean stew" {
			t.Errorf("the week: %s", names(got))
		}
		if got := list(admin, sunday, sunday); names(got) != "Bean stew" {
			t.Errorf("the last day of the week: %s", names(got))
		}
		if got := list(admin, nextMonday, nextMonday); len(got) != 0 {
			t.Errorf("the day after the week: %s", names(got))
		}
		if got := list(admin, "2026-12-13", "2026-12-13"); len(got) != 0 {
			t.Errorf("the day before the week: %s", names(got))
		}
		// From the week to a day, and back.
		var out planEntry
		admin.want(200, "PUT", entries+"/"+weekly.ID, obj{"day": monday, "entryType": "dinner", "recipeId": stew}, &out)
		if out.WholeWeek || out.Position != 1 {
			t.Errorf("to a day: %+v", out)
		}
		admin.want(200, "PUT", entries+"/"+weekly.ID, obj{"day": monday, "wholeWeek": true, "entryType": "dinner", "recipeId": stew}, &out)
		if !out.WholeWeek || out.Position != 0 {
			t.Errorf("back to the week: %+v", out)
		}
		if got := list(admin, monday, monday); names(got) != "Bean stew, Tomato soup, Leftovers, Lemon cake" {
			t.Errorf("monday: %s", names(got))
		}
	})

	t.Run("a new order", func(t *testing.T) {
		order := "/api/v1/meal-plan/order"
		ids := func(day string, week bool) []string {
			var out []string
			for _, it := range list(admin, day, day) {
				if it.Day == day && it.WholeWeek == week {
					out = append(out, it.ID)
				}
			}
			return out
		}
		mon, tue := ids(monday, false), ids(tuesday, false)
		// Turn Monday around, and move its last entry to the start of Tuesday.
		slices.Reverse(mon)
		moved := mon[len(mon)-1]
		ann.want(204, "PUT", order, obj{"lists": []obj{
			{"day": monday, "entryIds": mon[:len(mon)-1]},
			{"day": tuesday, "entryIds": append([]string{moved}, tue...)},
		}}, nil)
		if got := list(admin, monday, tuesday); names(got) != "Bean stew, Lemon cake, Leftovers, Tomato soup, Porridge, Joe's pie" {
			t.Errorf("after the order: %s", names(got))
		}
		// From a day to the week.
		ann.want(204, "PUT", order, obj{"lists": []obj{
			{"day": monday, "wholeWeek": true, "entryIds": []string{weekly.ID, moved}},
			{"day": tuesday, "entryIds": tue},
		}}, nil)
		got := list(admin, monday, tuesday)
		if names(got) != "Bean stew, Tomato soup, Lemon cake, Leftovers, Porridge, Joe's pie" || !got[1].WholeWeek {
			t.Errorf("after the move to the week: %s", names(got))
		}

		// A list that another person changed in the meantime.
		stale := ids(monday, false)
		extra := add(ann, obj{"day": monday, "entryType": "snack", "title": "Apple"})
		admin.want(409, "PUT", order, obj{"lists": []obj{{"day": monday, "entryIds": stale}}}, nil)
		admin.want(409, "PUT", order, obj{"lists": []obj{{"day": monday, "entryIds": append(stale, tue[0])}}}, nil)
		admin.want(204, "PUT", order, obj{"lists": []obj{{"day": monday, "entryIds": append([]string{extra.ID}, stale...)}}}, nil)
		if got := list(admin, monday, monday); names(got) != "Bean stew, Tomato soup, Apple, Lemon cake, Leftovers" {
			t.Errorf("after the third order: %s", names(got))
		}
		admin.want(422, "PUT", order, obj{"lists": []obj{{"day": monday, "entryIds": stale}, {"day": monday, "entryIds": []string{}}}}, nil)
		admin.want(422, "PUT", order, obj{"lists": []obj{{"day": monday, "entryIds": []string{extra.ID, extra.ID}}}}, nil)
		admin.want(422, "PUT", order, obj{"lists": []obj{}}, nil)
		admin.want(204, "DELETE", entries+"/"+extra.ID, nil, nil)
	})

	t.Run("remove an entry", func(t *testing.T) {
		before := list(admin, monday, monday)
		ann.want(204, "DELETE", entries+"/"+before[2].ID, nil, nil)
		ann.want(404, "DELETE", entries+"/"+before[2].ID, nil, nil)
		got := list(admin, monday, monday)
		if names(got) != "Bean stew, Tomato soup, Leftovers" {
			t.Errorf("after the delete: %s", names(got))
		}
		// The week list has positions 0 and 1, and the day list starts at 0 again.
		if got[0].Position != 0 || got[1].Position != 1 || got[2].Position != 0 {
			t.Errorf("positions: %d %d %d", got[0].Position, got[1].Position, got[2].Position)
		}
	})

	t.Run("a deleted recipe leaves its name", func(t *testing.T) {
		entry := add(admin, obj{"day": nextMonday, "entryType": "dinner", "recipeId": cake, "note": "birthday"})
		titled := add(admin, obj{"day": nextMonday, "entryType": "dessert", "recipeId": cake, "title": "Birthday cake"})
		admin.want(204, "DELETE", "/api/v1/recipes/"+cake, nil, nil)
		var out planEntry
		admin.want(200, "GET", entries+"/"+entry.ID, nil, &out)
		if out.Recipe != nil || out.Title != "Lemon cake" || out.Note != "birthday" {
			t.Errorf("after the recipe is deleted: %+v", out)
		}
		admin.want(200, "GET", entries+"/"+titled.ID, nil, &out)
		if out.Recipe != nil || out.Title != "Birthday cake" {
			t.Errorf("an entry with its own title: %+v", out)
		}
	})

	rules := "/api/v1/meal-plan/rules"
	t.Run("rules", func(t *testing.T) {
		var out struct{ Items []planRule }
		admin.want(200, "GET", rules, nil, &out)
		if len(out.Items) != 0 {
			t.Fatalf("a new household has %d rules", len(out.Items))
		}
		var rule planRule
		ann.want(201, "POST", rules, obj{"weekday": "monday", "entryType": "dinner", "filter": " tags.id IN [" + quick + "] "}, &rule)
		if rule.Weekday != "monday" || rule.EntryType != "dinner" || rule.Filter != "tags.id IN ["+quick+"]" {
			t.Errorf("rule: %+v", rule)
		}
		for name, body := range map[string]obj{
			"no filter":           {"weekday": "monday"},
			"an empty filter":     {"filter": "   "},
			"a filter with error": {"filter": "tags.id IN"},
			"an unknown field":    {"filter": "rating > 3"},
			"an unknown weekday":  {"weekday": "someday", "filter": "name LIKE \"%soup%\""},
			"an unknown type":     {"entryType": "brunch", "filter": "name LIKE \"%soup%\""},
		} {
			if got := admin.call("POST", rules, body, nil); got != 422 {
				t.Errorf("%s: status %d, want 422", name, got)
			}
		}
		var changed planRule
		admin.want(200, "PUT", rules+"/"+rule.ID, obj{"entryType": "dinner", "filter": "tags.id IN [" + quick + "]"}, &changed)
		if changed.Weekday != "" || changed.EntryType != "dinner" {
			t.Errorf("a rule for every day: %+v", changed)
		}
		admin.want(200, "GET", rules+"/"+rule.ID, nil, &rule)
		admin.want(422, "PUT", rules+"/"+rule.ID, obj{"filter": "nope"}, nil)
		for _, c := range []*client{joe, eve} {
			c.want(200, "GET", rules, nil, &out)
			if len(out.Items) != 0 {
				t.Errorf("another household sees %d rules", len(out.Items))
			}
			c.want(404, "GET", rules+"/"+rule.ID, nil, nil)
			c.want(404, "PUT", rules+"/"+rule.ID, obj{"filter": "name = \"x\""}, nil)
			c.want(404, "DELETE", rules+"/"+rule.ID, nil, nil)
		}
		admin.want(200, "GET", rules, nil, &out)
		if len(out.Items) != 1 {
			t.Errorf("rules: %+v", out.Items)
		}
	})

	t.Run("a random entry follows the rules", func(t *testing.T) {
		random := entries + "/random"
		const day = "2026-12-23" // a Wednesday
		// Dinner must be quick: only the soup is.
		for range 5 {
			var out planEntry
			admin.want(201, "POST", random, obj{"day": day, "entryType": "dinner"}, &out)
			if out.Recipe == nil || out.Recipe.Name != "Tomato soup" || out.Day != day || out.EntryType != "dinner" {
				t.Fatalf("random dinner: %+v", out)
			}
		}
		// A second rule for Wednesdays that no quick recipe fits.
		var strict planRule
		admin.want(201, "POST", rules, obj{"weekday": "wednesday", "filter": "tags.id IN [" + sweet + "]"}, &strict)
		admin.want(409, "POST", random, obj{"day": day, "entryType": "dinner"}, nil)
		// The rule is not for Thursdays, and not for an entry for the week.
		admin.want(201, "POST", random, obj{"day": "2026-12-24", "entryType": "dinner"}, nil)
		var weekEntry planEntry
		admin.want(201, "POST", random, obj{"day": "2026-12-21", "wholeWeek": true, "entryType": "dinner"}, &weekEntry)
		if !weekEntry.WholeWeek || weekEntry.Recipe == nil || weekEntry.Recipe.Name != "Tomato soup" {
			t.Errorf("random entry for the week: %+v", weekEntry)
		}
		// Lunch on a Wednesday has only the sweet rule: Joe's pie, a recipe of another household.
		var lunch planEntry
		admin.want(201, "POST", random, obj{"day": day, "entryType": "lunch"}, &lunch)
		if lunch.Recipe == nil || lunch.Recipe.Name != "Joe's pie" {
			t.Errorf("random lunch: %+v", lunch)
		}
		// Joe's household has no rules, so each recipe of the group is possible, and no recipe of another group.
		seen := map[string]bool{}
		for range 30 {
			var out planEntry
			joe.want(201, "POST", random, obj{"day": day, "entryType": "snack"}, &out)
			seen[out.Recipe.Name] = true
		}
		if seen["Eve's salad"] || len(seen) < 2 {
			t.Errorf("random recipes without rules: %v", seen)
		}
		admin.want(204, "DELETE", rules+"/"+strict.ID, nil, nil)
		admin.want(404, "DELETE", rules+"/"+strict.ID, nil, nil)
		admin.want(201, "POST", random, obj{"day": day, "entryType": "dinner"}, nil)
		admin.want(422, "POST", random, obj{"day": day, "entryType": "brunch"}, nil)
		admin.want(422, "POST", random, obj{"entryType": "dinner"}, nil)
	})

	t.Run("a deleted household takes its plan with it", func(t *testing.T) {
		var n int
		if err := e.pool.QueryRow(t.Context(), "SELECT count(*) FROM meal_plan_entries WHERE household_id = $1", other.ID).Scan(&n); err != nil || n == 0 {
			t.Fatalf("entries of the other household: %d, %v", n, err)
		}
		// The recipes of the household go in the same statement, and their trigger changes entries of both households.
		if _, err := e.pool.Exec(t.Context(), "DELETE FROM users WHERE household_id = $1", other.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := e.pool.Exec(t.Context(), "DELETE FROM households WHERE id = $1", other.ID); err != nil {
			t.Fatal(err)
		}
		if err := e.pool.QueryRow(t.Context(), "SELECT count(*) FROM meal_plan_entries WHERE household_id = $1", other.ID).Scan(&n); err != nil || n != 0 {
			t.Errorf("entries after the household is deleted: %d, %v", n, err)
		}
		// Joe's pie was in the plan of the first household: its entries stay, with the name.
		got := list(admin, tuesday, tuesday)
		if !strings.Contains(names(got), "Joe's pie") {
			t.Errorf("tuesday after the delete: %s", names(got))
		}
		for _, it := range got {
			if it.Recipe != nil && it.Recipe.Name == "Joe's pie" {
				t.Errorf("the entry still has the deleted recipe: %+v", it)
			}
		}
	})
}
