package server

import (
	"net/url"
	"sort"
	"testing"

	"github.com/google/uuid"
)

type recipeRef struct{ ID, Name, Slug string }

type recipeIngredient struct {
	ID           string
	Title        string
	Quantity     *float64
	Unit         *struct{ ID, Name, Abbreviation string }
	Food         *struct{ ID, Name, PluralName string }
	Note         string
	OriginalText string
	Recipe       *recipeRef
}

type recipe struct {
	ID, Name, Slug, Description string
	HouseholdID, OwnerID        string
	PrepTime, TotalTime         string
	PrepSeconds, TotalSeconds   *int32
	PerformSeconds              *int32
	SourceURL                   string
	Image                       *struct{ Original, Medium, Small string }
	Servings                    float64
	Tags, Categories, Tools     []recipeRef
	Nutrition                   map[string]string
	Extras                      map[string]any
	Settings                    struct{ Public, ShowNutrition, Locked bool }
	Ingredients                 []recipeIngredient
	Instructions                []struct {
		ID, Title, Text string
		IngredientIDs   []string
	}
	Notes              []struct{ ID, Title, Text string }
	CanEdit, CanDelete bool
}

func (r recipe) name() string { return r.Name }

type obj = map[string]any

func TestRecipes(t *testing.T) {
	e := newEnv(t, true)
	admin, adminMe := e.setup(t, "ben")
	ann, annMe := e.join(t, admin, "ann") // same household
	bob, _ := e.join(t, admin, "bob")     // same household
	var other struct{ ID string }
	admin.want(201, "POST", "/api/v1/groups/self/households", obj{"name": "Joneses"}, &other)
	joe := e.otherHousehold(t, admin, other.ID, "joe")
	eve := newClient(t, e.url) // another group
	eve.want(201, "POST", "/api/v1/auth/register", account("eve"), nil)

	const base = "/api/v1/recipes"
	var cup, flour, onion, dinner, quick, mains, pot, produce struct{ ID string }
	admin.want(201, "POST", "/api/v1/labels", obj{"name": "Produce"}, &produce)
	admin.want(201, "POST", "/api/v1/units", obj{"name": "cup", "pluralName": "cups", "abbreviation": "c"}, &cup)
	admin.want(201, "POST", "/api/v1/foods", obj{"name": "flour"}, &flour)
	admin.want(201, "POST", "/api/v1/foods", obj{"name": "onion", "pluralName": "onions", "labelId": produce.ID}, &onion)
	admin.want(201, "POST", "/api/v1/tags", obj{"name": "Dinner"}, &dinner)
	admin.want(201, "POST", "/api/v1/tags", obj{"name": "Quick"}, &quick)
	admin.want(201, "POST", "/api/v1/categories", obj{"name": "Mains"}, &mains)
	admin.want(201, "POST", "/api/v1/tools", obj{"name": "Stock pot"}, &pot)
	var eveFood, eveTag struct{ ID string }
	eve.want(201, "POST", "/api/v1/foods", obj{"name": "salt"}, &eveFood)
	eve.want(201, "POST", "/api/v1/tags", obj{"name": "Eve's"}, &eveTag)

	t.Run("create with only a name", func(t *testing.T) {
		var r recipe
		ann.want(201, "POST", base, obj{"name": "  Plain Rice "}, &r)
		if r.Name != "Plain Rice" || r.Slug != "plain-rice" || r.OwnerID != annMe.ID || r.HouseholdID != annMe.Household.ID {
			t.Fatalf("recipe: %+v", r)
		}
		if !r.Settings.Public || r.Settings.Locked || !r.CanEdit || !r.CanDelete {
			t.Fatalf("defaults: %+v", r)
		}
		if r.Ingredients == nil || r.Instructions == nil || r.Notes == nil || r.Tags == nil || r.Extras == nil {
			t.Fatalf("lists must not be null: %+v", r)
		}
		ann.want(422, "POST", base, obj{"name": "   "}, nil)
		ann.want(422, "POST", base, obj{}, nil)
		ann.want(204, "DELETE", base+"/"+r.ID, nil, nil)
		ann.want(404, "GET", base+"/"+r.ID, nil, nil)
	})

	// Ann owns the soup.
	tmpFlour, tmpOnion := uuid.NewString(), uuid.NewString()
	soupBody := obj{
		"name": "Tomato Soup", "description": "A warm bowl for cold days.",
		"prepTime": "15 minutes", "totalTime": "1 hour 5 minutes", "servings": 4,
		"sourceUrl":   "https://example.com/soup",
		"nutrition":   obj{"calories": "250 kcal", "proteinContent": " "},
		"extras":      obj{"imported": true},
		"tagIds":      []string{dinner.ID, quick.ID},
		"categoryIds": []string{mains.ID},
		"toolIds":     []string{pot.ID},
		"ingredients": []obj{
			{"id": tmpFlour, "title": "Base", "quantity": 0.5, "unitId": cup.ID, "foodId": flour.ID, "note": "sifted", "originalText": "1/2 cup flour, sifted"},
			{"id": tmpOnion, "quantity": 2, "foodId": onion.ID},
			{"note": "a pinch of saffron"},
		},
		"instructions": []obj{
			{"title": "Start", "text": "Cook the **onions**.", "ingredientIds": []string{tmpOnion}},
			{"text": "Stir in the flour.", "ingredientIds": []string{tmpFlour, tmpOnion}},
		},
		"notes": []obj{{"title": "Tip", "text": "Freezes well."}},
	}
	var soup recipe
	ann.want(201, "POST", base, soupBody, &soup)

	t.Run("create stores the whole recipe", func(t *testing.T) {
		if soup.Slug != "tomato-soup" || soup.Servings != 4 || soup.Extras["imported"] != true {
			t.Fatalf("soup: %+v", soup)
		}
		if soup.PrepSeconds == nil || *soup.PrepSeconds != 900 || soup.TotalSeconds == nil || *soup.TotalSeconds != 3900 {
			t.Fatalf("times: %v %v", soup.PrepSeconds, soup.TotalSeconds)
		}
		if len(soup.Nutrition) != 1 || soup.Nutrition["calories"] != "250 kcal" {
			t.Fatalf("nutrition: %v", soup.Nutrition)
		}
		if !eq(names(soup.Tags), []string{"Dinner", "Quick"}) || len(soup.Categories) != 1 || len(soup.Tools) != 1 || soup.Tools[0].Slug != "stock-pot" {
			t.Fatalf("organizers: %+v %+v %+v", soup.Tags, soup.Categories, soup.Tools)
		}
		in := soup.Ingredients
		if len(in) != 3 || in[0].Unit == nil || in[0].Unit.Abbreviation != "c" || in[0].Food == nil || in[0].Food.Name != "flour" ||
			*in[0].Quantity != 0.5 || in[0].Title != "Base" || in[1].Food.PluralName != "onions" || in[2].Food != nil || in[2].Quantity != nil {
			t.Fatalf("ingredients: %+v", in)
		}
		// The ids we sent were temporary. The links follow the saved ids.
		if in[0].ID == tmpFlour || in[1].ID == tmpOnion {
			t.Fatal("temporary ingredient ids were stored")
		}
		st := soup.Instructions
		if len(st) != 2 || !eq(st[0].IngredientIDs, []string{in[1].ID}) || !eq(st[1].IngredientIDs, []string{in[0].ID, in[1].ID}) {
			t.Fatalf("instructions: %+v", st)
		}
		if len(soup.Notes) != 1 || soup.Notes[0].Title != "Tip" {
			t.Fatalf("notes: %+v", soup.Notes)
		}

		var again recipe
		joe.want(200, "GET", base+"/"+soup.ID, nil, &again) // the whole group can read
		if again.Name != soup.Name || len(again.Ingredients) != 3 || again.CanEdit || again.CanDelete {
			t.Fatalf("joe's view: %+v", again)
		}
		bob.want(200, "GET", base+"/slug/tomato-soup", nil, &again)
		if again.ID != soup.ID || !again.CanEdit || again.CanDelete {
			t.Fatalf("bob's view: %+v", again)
		}
		bob.want(404, "GET", base+"/slug/no-such-soup", nil, nil)
		eve.want(404, "GET", base+"/"+soup.ID, nil, nil)
		eve.want(404, "GET", base+"/slug/tomato-soup", nil, nil)
		eve.want(404, "PUT", base+"/"+soup.ID, obj{"name": "Mine"}, nil)
		eve.want(404, "DELETE", base+"/"+soup.ID, nil, nil)
		newClient(t, e.url).want(401, "GET", base, nil, nil)
	})

	t.Run("slugs are unique in the group", func(t *testing.T) {
		var a, b recipe
		bob.want(201, "POST", base, obj{"name": "Tomato soup!"}, &a)
		bob.want(201, "POST", base, obj{"name": "Tomato  Soup"}, &b)
		if a.Slug != "tomato-soup-1" || b.Slug != "tomato-soup-2" {
			t.Fatalf("slugs: %s %s", a.Slug, b.Slug)
		}
		// The slug stays when the name's slug stays, and follows a new name.
		bob.want(200, "PUT", base+"/"+a.ID, obj{"name": "Tomato Soup"}, &a)
		if a.Slug != "tomato-soup-1" {
			t.Fatalf("slug changed: %s", a.Slug)
		}
		bob.want(200, "PUT", base+"/"+a.ID, obj{"name": "Roast Tomato Soup"}, &a)
		if a.Slug != "roast-tomato-soup" {
			t.Fatalf("slug did not follow the name: %s", a.Slug)
		}
		bob.want(204, "DELETE", base+"/"+a.ID, nil, nil)
		bob.want(204, "DELETE", base+"/"+b.ID, nil, nil)
		// The same slug is free in another group.
		var theirs recipe
		eve.want(201, "POST", base, obj{"name": "Tomato Soup"}, &theirs)
		if theirs.Slug != "tomato-soup" {
			t.Fatalf("other group slug: %s", theirs.Slug)
		}
	})

	t.Run("update replaces the content and keeps ids", func(t *testing.T) {
		flourID, onionID, stepID := soup.Ingredients[0].ID, soup.Ingredients[1].ID, soup.Instructions[1].ID
		tmp := uuid.NewString()
		var got recipe
		ann.want(200, "PUT", base+"/"+soup.ID, obj{
			"name": "Tomato Soup", "totalTime": "overnight", "tagIds": []string{dinner.ID},
			"ingredients": []obj{
				{"id": onionID, "quantity": 3, "foodId": onion.ID},
				{"id": tmp, "note": "basil"},
				{"id": flourID, "quantity": 1, "unitId": cup.ID, "foodId": flour.ID},
			},
			"instructions": []obj{{"id": stepID, "text": "Stir.", "ingredientIds": []string{tmp, flourID}}},
		}, &got)
		in := got.Ingredients
		if len(in) != 3 || in[0].ID != onionID || in[2].ID != flourID || in[1].ID == tmp || *in[0].Quantity != 3 {
			t.Fatalf("ingredients: %+v", in)
		}
		if len(got.Instructions) != 1 || got.Instructions[0].ID != stepID || !eq(got.Instructions[0].IngredientIDs, []string{in[1].ID, in[2].ID}) {
			t.Fatalf("instructions: %+v", got.Instructions)
		}
		// What the body leaves out is cleared. Settings are kept.
		if got.Description != "" || got.PrepSeconds != nil || got.TotalTime != "overnight" || got.TotalSeconds != nil ||
			len(got.Notes) != 0 || len(got.Nutrition) != 0 || len(got.Categories) != 0 || len(got.Tools) != 0 ||
			!eq(names(got.Tags), []string{"Dinner"}) || !got.Settings.Public || got.Slug != "tomato-soup" {
			t.Fatalf("after update: %+v", got)
		}
		// Explicit seconds win over the text.
		ann.want(200, "PUT", base+"/"+soup.ID, obj{"name": "Tomato Soup", "totalTime": "overnight", "totalSeconds": 28800}, &got)
		if got.TotalSeconds == nil || *got.TotalSeconds != 28800 {
			t.Fatalf("seconds: %v", got.TotalSeconds)
		}
		ann.want(200, "PUT", base+"/"+soup.ID, soupBody, &soup)
	})

	t.Run("bad references", func(t *testing.T) {
		ann.want(422, "POST", base, obj{"name": "X", "ingredients": []obj{{"foodId": eveFood.ID}}}, nil)
		ann.want(422, "POST", base, obj{"name": "X", "ingredients": []obj{{"unitId": uuid.NewString()}}}, nil)
		ann.want(422, "POST", base, obj{"name": "X", "tagIds": []string{eveTag.ID}}, nil)
		ann.want(422, "POST", base, obj{"name": "X", "instructions": []obj{{"text": "Go", "ingredientIds": []string{uuid.NewString()}}}}, nil)
		ann.want(422, "POST", base, obj{"name": "X", "ingredients": []obj{{"quantity": -1}}}, nil)
		var list page[recipe]
		ann.want(200, "GET", base+"?q=X", nil, &list)
		if len(list.Items) != 0 {
			t.Fatalf("a failed create left a recipe: %v", names(list.Items))
		}
	})

	t.Run("who can edit and delete", func(t *testing.T) {
		body := func(extra obj) obj {
			b := obj{}
			for k, v := range soupBody {
				b[k] = v
			}
			for k, v := range extra {
				b[k] = v
			}
			return b
		}
		settings := func(locked bool) obj {
			return obj{"public": true, "showNutrition": false, "showAssets": false, "landscapeView": false, "disableComments": false, "locked": locked}
		}
		// Same household: edit yes, delete and lock no.
		bob.want(200, "PUT", base+"/"+soup.ID, body(obj{"description": "Bob was here."}), nil)
		bob.want(403, "DELETE", base+"/"+soup.ID, nil, nil)
		bob.want(403, "PUT", base+"/"+soup.ID, body(obj{"settings": settings(true)}), nil)
		// Another household: not while the household keeps edits to itself (the default).
		joe.want(403, "PUT", base+"/"+soup.ID, body(nil), nil)
		joe.want(403, "DELETE", base+"/"+soup.ID, nil, nil)
		var hh struct {
			Name            string
			LockRecipeEdits bool
		}
		admin.want(200, "GET", "/api/v1/households/self", nil, &hh)
		if !hh.LockRecipeEdits {
			t.Fatal("lockRecipeEdits should default to true")
		}
		admin.want(200, "PUT", "/api/v1/households/self", obj{"name": hh.Name, "private": false, "lockRecipeEdits": false, "firstDayOfWeek": 0}, &hh)
		if hh.LockRecipeEdits {
			t.Fatal("lockRecipeEdits did not change")
		}
		joe.want(200, "PUT", base+"/"+soup.ID, body(obj{"description": "Joe was here."}), nil)
		joe.want(403, "DELETE", base+"/"+soup.ID, nil, nil)
		// The owner locks the recipe: now only the owner and admins can edit.
		var got recipe
		ann.want(200, "PUT", base+"/"+soup.ID, body(obj{"settings": settings(true)}), &got)
		if !got.Settings.Locked || got.Description != "A warm bowl for cold days." {
			t.Fatalf("locked: %+v", got)
		}
		bob.want(403, "PUT", base+"/"+soup.ID, body(nil), nil)
		joe.want(403, "PUT", base+"/"+soup.ID, body(nil), nil)
		bob.want(200, "GET", base+"/"+soup.ID, nil, &got)
		if got.CanEdit || got.CanDelete {
			t.Fatalf("bob's view of a locked recipe: %+v", got)
		}
		// A body without settings keeps the lock.
		ann.want(200, "PUT", base+"/"+soup.ID, body(nil), &got)
		if !got.Settings.Locked {
			t.Fatal("the lock was lost")
		}
		admin.want(200, "PUT", base+"/"+soup.ID, body(obj{"settings": settings(false)}), &got)
		if got.Settings.Locked || got.OwnerID != annMe.ID || got.HouseholdID != adminMe.Household.ID {
			t.Fatalf("admin unlock: %+v", got)
		}
		soup = got
	})

	t.Run("recipes as ingredients", func(t *testing.T) {
		var stock, stew recipe
		ann.want(201, "POST", base, obj{"name": "Stock"}, &stock)
		ann.want(201, "POST", base, obj{"name": "Stew", "ingredients": []obj{{"quantity": 1, "recipeId": stock.ID}}}, &stew)
		if r := stew.Ingredients[0].Recipe; r == nil || r.ID != stock.ID || r.Slug != "stock" {
			t.Fatalf("sub-recipe: %+v", stew.Ingredients[0])
		}
		ann.want(422, "PUT", base+"/"+stock.ID, obj{"name": "Stock", "ingredients": []obj{{"recipeId": stock.ID}}}, nil)
		ann.want(422, "PUT", base+"/"+stock.ID, obj{"name": "Stock", "ingredients": []obj{{"recipeId": stew.ID}}}, nil)
		var theirs recipe
		eve.want(201, "POST", base, obj{"name": "Eve's stock"}, &theirs)
		ann.want(422, "POST", base, obj{"name": "X", "ingredients": []obj{{"recipeId": theirs.ID}}}, nil)
		eve.want(204, "DELETE", base+"/"+theirs.ID, nil, nil)
		// Deleting the stock keeps the line and drops the link.
		ann.want(204, "DELETE", base+"/"+stock.ID, nil, nil)
		var after recipe
		ann.want(200, "GET", base+"/"+stew.ID, nil, &after)
		if len(after.Ingredients) != 1 || after.Ingredients[0].Recipe != nil {
			t.Fatalf("after delete: %+v", after.Ingredients)
		}
		ann.want(204, "DELETE", base+"/"+stew.ID, nil, nil)
	})

	// More recipes for the list tests.
	var bread, salad, cake recipe
	breadBody := obj{
		"name": "Soda Bread", "description": "No yeast needed.", "totalTime": "50 min", "categoryIds": []string{mains.ID},
		"ingredients": []obj{{"quantity": 3, "unitId": cup.ID, "foodId": flour.ID}},
	}
	admin.want(201, "POST", base, breadBody, &bread)
	joe.want(201, "POST", base, obj{
		"name": "Onion Salad", "totalTime": "10 minutes", "tagIds": []string{quick.ID},
		"ingredients": []obj{{"quantity": 1, "foodId": onion.ID}, {"note": "ripe tomatoes"}},
	}, &salad)
	bob.want(201, "POST", base, obj{"name": "Crème Cake", "description": "Not a soup."}, &cake)

	list := func(c *client, query string) []string {
		t.Helper()
		var p page[recipe]
		c.want(200, "GET", base+"?"+query, nil, &p)
		return names(p.Items)
	}
	filtered := func(expr string) []string {
		t.Helper()
		return list(ann, "filter="+url.QueryEscape(expr))
	}

	t.Run("list and search", func(t *testing.T) {
		if got := list(joe, ""); !eq(got, []string{"Crème Cake", "Onion Salad", "Soda Bread", "Tomato Soup"}) {
			t.Fatalf("all: %v", got)
		}
		if got := list(eve, ""); !eq(got, []string{"Tomato Soup"}) {
			t.Fatalf("other group: %v", got)
		}
		// The name match comes before the description match.
		if got := list(ann, "q=soup"); !eq(got, []string{"Tomato Soup", "Crème Cake"}) {
			t.Fatalf("soup: %v", got)
		}
		// Words can be in the name, a note or a food, in any order, without accents.
		if got := list(ann, "q=tomato"); !eq(got, []string{"Tomato Soup", "Onion Salad"}) {
			t.Fatalf("tomato: %v", got)
		}
		if got := list(ann, "q="+url.QueryEscape("salad ONIONS")); !eq(got, []string{"Onion Salad"}) {
			t.Fatalf("salad onions: %v", got)
		}
		if got := list(ann, "q=flour"); !eq(got, []string{"Soda Bread", "Tomato Soup"}) {
			t.Fatalf("flour: %v", got)
		}
		if got := list(ann, "q=creme"); !eq(got, []string{"Crème Cake"}) {
			t.Fatalf("creme: %v", got)
		}
		if got := list(ann, "q="+url.QueryEscape("soup bread")); len(got) != 0 {
			t.Fatalf("soup bread: %v", got)
		}
		if got := list(ann, "q="+url.QueryEscape("%")); len(got) != 0 {
			t.Fatalf("percent: %v", got)
		}
		// A list item has its organizers and no ingredient list.
		var p page[recipe]
		ann.want(200, "GET", base+"?q=tomato+soup", nil, &p)
		if len(p.Items) != 1 || !eq(names(p.Items[0].Tags), []string{"Dinner", "Quick"}) || p.Items[0].Ingredients != nil {
			t.Fatalf("summary: %+v", p.Items)
		}
	})

	t.Run("sort and pages", func(t *testing.T) {
		if got := list(ann, "sort=name&order=desc"); !eq(got, []string{"Tomato Soup", "Soda Bread", "Onion Salad", "Crème Cake"}) {
			t.Fatalf("name desc: %v", got)
		}
		if got := list(ann, "sort=createdAt"); !eq(got, []string{"Tomato Soup", "Soda Bread", "Onion Salad", "Crème Cake"}) {
			t.Fatalf("created: %v", got)
		}
		if got := list(ann, "sort=createdAt&order=desc"); !eq(got, []string{"Crème Cake", "Onion Salad", "Soda Bread", "Tomato Soup"}) {
			t.Fatalf("created desc: %v", got)
		}
		ann.want(200, "PUT", base+"/"+bread.ID, breadBody, nil)
		if got := list(ann, "sort=updatedAt&order=desc&limit=1"); !eq(got, []string{"Soda Bread"}) {
			t.Fatalf("updated desc: %v", got)
		}
		ann.want(422, "GET", base+"?sort=size", nil, nil)

		walk := func(query string) []string {
			t.Helper()
			var all []string
			cursor := ""
			for range 6 {
				var p page[recipe]
				ann.want(200, "GET", base+"?limit=1&"+query+"&cursor="+url.QueryEscape(cursor), nil, &p)
				all = append(all, names(p.Items)...)
				if cursor = p.NextCursor; cursor == "" {
					return all
				}
			}
			t.Fatalf("%s: the pages do not end: %v", query, all)
			return nil
		}
		if got := walk("sort=name"); !eq(got, []string{"Crème Cake", "Onion Salad", "Soda Bread", "Tomato Soup"}) {
			t.Fatalf("pages by name: %v", got)
		}
		if got := walk("sort=createdAt&order=desc"); !eq(got, []string{"Crème Cake", "Onion Salad", "Soda Bread", "Tomato Soup"}) {
			t.Fatalf("pages by created desc: %v", got)
		}
		if got := walk("q=o"); len(got) != 4 {
			t.Fatalf("pages by relevance: %v", got)
		}
		// A random order has every recipe one time, and a seed repeats it.
		first, second := walk("sort=random&seed=a"), list(ann, "sort=random&seed=a")
		if !eq(first, second) {
			t.Fatalf("seeded random: %v then %v", first, second)
		}
		unseeded := walk("sort=random")
		sort.Strings(unseeded)
		if !eq(unseeded, []string{"Crème Cake", "Onion Salad", "Soda Bread", "Tomato Soup"}) {
			t.Fatalf("random pages: %v", unseeded)
		}
		// A cursor only works with the order that made it.
		var p page[recipe]
		ann.want(200, "GET", base+"?limit=1&sort=name", nil, &p)
		ann.want(422, "GET", base+"?sort=createdAt&cursor="+url.QueryEscape(p.NextCursor), nil, nil)
		ann.want(422, "GET", base+"?sort=name&order=desc&cursor="+url.QueryEscape(p.NextCursor), nil, nil)
		ann.want(422, "GET", base+"?cursor=garbage", nil, nil)
	})

	t.Run("filter", func(t *testing.T) {
		tests := []struct {
			expr string
			want []string
		}{
			{`tags.slug = "quick"`, []string{"Onion Salad", "Tomato Soup"}},
			{`tags.id CONTAINS ALL [` + dinner.ID + `, ` + quick.ID + `]`, []string{"Tomato Soup"}},
			{`tags.slug NOT IN ["dinner"]`, []string{"Crème Cake", "Onion Salad", "Soda Bread"}},
			{`tags.id IS NULL`, []string{"Crème Cake", "Soda Bread"}},
			{`categories.name LIKE "MAIN%"`, []string{"Soda Bread", "Tomato Soup"}},
			{`tools.slug = stock-pot`, []string{"Tomato Soup"}},
			{`foods.id = ` + flour.ID, []string{"Soda Bread", "Tomato Soup"}},
			{`foods.name IN ["onion"] AND NOT foods.name = "flour"`, []string{"Onion Salad"}},
			{`foods.labelId = ` + produce.ID, []string{"Onion Salad", "Tomato Soup"}},
			{`foods.labelId NOT IN [` + produce.ID + `]`, []string{"Crème Cake", "Soda Bread"}},
			{`totalSeconds <= 3000`, []string{"Onion Salad", "Soda Bread"}},
			{`totalSeconds IS NULL`, []string{"Crème Cake"}},
			{`totalSeconds > 3000 OR tags.slug = "quick"`, []string{"Onion Salad", "Tomato Soup"}},
			{`householdId = ` + other.ID, []string{"Onion Salad"}},
			{`householdId != ` + other.ID + ` AND ownerId != ` + annMe.ID, []string{"Crème Cake", "Soda Bread"}},
			{`name LIKE "%cre_e%"`, []string{"Crème Cake"}},
			{`createdAt > $NOW-1h AND createdAt < $NOW+1h AND servings >= 4`, []string{"Tomato Soup"}},
			{`createdAt < 2020-01-01`, []string{}},
			{`locked = false AND public = true`, []string{"Crème Cake", "Onion Salad", "Soda Bread", "Tomato Soup"}},
		}
		for _, tt := range tests {
			if got := filtered(tt.expr); !eq(got, tt.want) {
				t.Errorf("%s: got %v, want %v", tt.expr, got, tt.want)
			}
		}
		// Search, filter and sort work together.
		if got := list(ann, "q=o&sort=name&order=desc&filter="+url.QueryEscape(`tags.slug = "quick"`)); !eq(got, []string{"Tomato Soup", "Onion Salad"}) {
			t.Fatalf("combined: %v", got)
		}
		for _, bad := range []string{`nope = 1`, `name =`, `totalSeconds = "x"`, `name = 'a'; DROP TABLE recipes`, `tags.id = abc`} {
			ann.want(422, "GET", base+"?filter="+url.QueryEscape(bad), nil, nil)
		}
		// A filter cannot reach another group.
		if got := list(eve, "filter="+url.QueryEscape(`tags.id = `+quick.ID+` OR name LIKE "%"`)); !eq(got, []string{"Tomato Soup"}) {
			t.Fatalf("eve's filter: %v", got)
		}
	})

	t.Run("deleting reference data keeps the recipe", func(t *testing.T) {
		admin.want(204, "DELETE", "/api/v1/foods/"+flour.ID, nil, nil)
		admin.want(204, "DELETE", "/api/v1/units/"+cup.ID, nil, nil)
		admin.want(204, "DELETE", "/api/v1/tags/"+quick.ID, nil, nil)
		var got recipe
		ann.want(200, "GET", base+"/"+soup.ID, nil, &got)
		in := got.Ingredients
		if len(in) != 3 || in[0].Food != nil || in[0].Unit != nil || in[0].OriginalText != "1/2 cup flour, sifted" || in[1].Food == nil {
			t.Fatalf("ingredients: %+v", in)
		}
		if !eq(names(got.Tags), []string{"Dinner"}) {
			t.Fatalf("tags: %+v", got.Tags)
		}
	})
}

func (r recipeRef) name() string { return r.Name }
