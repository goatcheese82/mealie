package server

import (
	"net/url"
	"strings"
	"testing"
)

type suggestion struct {
	Recipe       recipeRef
	MissingFoods []struct{ ID, Name, PluralName string }
	// SubstitutedFoods has the food of the recipe and the food to use.
	SubstitutedFoods []struct {
		Food, Substitute struct{ ID, Name, PluralName string }
	}
	MissingTools []struct{ ID, Name, Slug string }
}

// show gives a suggestion as "recipe: missing foods; food>substitute; missing tools".
func (s suggestion) show() string {
	missing, swaps, tools := []string{}, []string{}, []string{}
	for _, f := range s.MissingFoods {
		missing = append(missing, f.Name)
	}
	for _, f := range s.SubstitutedFoods {
		swaps = append(swaps, f.Food.Name+">"+f.Substitute.Name)
	}
	for _, f := range s.MissingTools {
		tools = append(tools, f.Name)
	}
	return s.Recipe.Name + ": " + strings.Join(missing, ",") + "; " + strings.Join(swaps, ",") + "; " + strings.Join(tools, ",")
}

func TestRecipeSuggestions(t *testing.T) {
	e := newEnv(t, true)
	admin, _ := e.setup(t, "ben")
	eve := newClient(t, e.url) // another group
	eve.want(201, "POST", "/api/v1/auth/register", account("eve"), nil)
	var other struct{ ID string }
	admin.want(201, "POST", "/api/v1/groups/self/households", obj{"name": "Neighbors"}, &other)
	joe := e.otherHousehold(t, admin, other.ID, "joe")

	create := func(path string, body obj) string {
		t.Helper()
		var out struct{ ID string }
		admin.want(201, "POST", path, body, &out)
		return out.ID
	}
	food := func(name string) string { return create("/api/v1/foods", obj{"name": name}) }
	tool := func(name string) string { return create("/api/v1/tools", obj{"name": name}) }
	egg, flour, milk, butter, sugar := food("egg"), food("flour"), food("milk"), food("butter"), food("sugar")
	margarine, oil, oatMilk, salt, rice := food("margarine"), food("oil"), food("oat milk"), food("salt"), food("rice")
	pan, whisk, oven := tool("pan"), tool("whisk"), tool("oven")
	quick := create("/api/v1/tags", obj{"name": "Quick"})

	// butter can be margarine in each recipe. milk can be oat milk.
	admin.want(200, "PUT", "/api/v1/foods/"+butter, obj{"name": "butter", "substitutions": []obj{{"foodId": margarine}}}, nil)
	admin.want(200, "PUT", "/api/v1/foods/"+milk, obj{"name": "milk", "pluralName": "milks", "substitutions": []obj{{"foodId": oatMilk}}}, nil)

	lines := func(foods ...string) []obj {
		out := []obj{}
		for _, id := range foods {
			out = append(out, obj{"foodId": id})
		}
		return out
	}
	create("/api/v1/recipes", obj{"name": "Omelet", "tagIds": []string{quick}, "toolIds": []string{pan},
		"ingredients": append(lines(egg, butter), obj{"note": "a pinch of pepper"})})
	create("/api/v1/recipes", obj{"name": "Pancakes", "toolIds": []string{pan, whisk},
		// The egg is on two lines, and counts one time.
		"ingredients": lines(flour, egg, milk, egg, sugar)})
	// In this recipe only, oil can replace butter. That comes before margarine.
	create("/api/v1/recipes", obj{"name": "Cake", "toolIds": []string{oven, whisk}, "ingredients": []obj{
		{"foodId": flour}, {"foodId": egg}, {"foodId": sugar},
		{"foodId": butter, "substitutions": []obj{{"note": "apple sauce"}, {"foodId": oil}}},
	}})
	create("/api/v1/recipes", obj{"name": "Plain Rice", "ingredients": lines(rice, salt)})
	create("/api/v1/recipes", obj{"name": "Notes Only", "ingredients": []obj{{"note": "something"}}})
	var eveFood, eveRecipe struct{ ID string }
	eve.want(201, "POST", "/api/v1/foods", obj{"name": "egg"}, &eveFood)
	eve.want(201, "POST", "/api/v1/recipes", obj{"name": "Eve's Eggs", "ingredients": lines(eveFood.ID)}, &eveRecipe)

	find := func(c *client, q url.Values) []string {
		t.Helper()
		var out struct{ Items []suggestion }
		c.want(200, "GET", "/api/v1/recipes/suggestions?"+q.Encode(), nil, &out)
		if out.Items == nil {
			t.Fatal("items must not be null")
		}
		shown := []string{}
		for _, s := range out.Items {
			if s.MissingFoods == nil || s.SubstitutedFoods == nil || s.MissingTools == nil {
				t.Fatalf("a list is null: %+v", s)
			}
			shown = append(shown, s.show())
		}
		return shown
	}
	check := func(c *client, q url.Values, want ...string) {
		t.Helper()
		if got := find(c, q); !eq(got, want) {
			t.Fatalf("%s\n got: %q\nwant: %q", q.Encode(), got, want)
		}
	}
	foods := func(ids ...string) url.Values { return url.Values{"foodIds": ids} }
	with := func(q url.Values, key string, values ...string) url.Values {
		out := url.Values{}
		for k, v := range q {
			out[k] = v
		}
		out[key] = values
		return out
	}

	t.Run("nothing to match", func(t *testing.T) {
		check(admin, url.Values{})
		check(admin, url.Values{"includeFoodsOnHand": {"false"}})
	})

	t.Run("foods", func(t *testing.T) {
		// Omelet needs butter. Cake needs flour, sugar and butter.
		// Pancakes needs flour, milk and sugar.
		check(admin, foods(egg), "Omelet: butter; ; ", "Cake: flour,sugar,butter; ; ", "Pancakes: flour,milk,sugar; ; ")
		// Two matched foods come before one.
		check(admin, foods(egg, flour), "Omelet: butter; ; ", "Cake: sugar,butter; ; ", "Pancakes: milk,sugar; ; ")
		check(admin, foods(egg, butter), "Omelet: ; ; ", "Cake: flour,sugar; ; ", "Pancakes: flour,milk,sugar; ; ")
		check(admin, foods(rice), "Plain Rice: salt; ; ")
		check(admin, with(foods(egg, butter), "limit", "1"), "Omelet: ; ; ")
	})

	t.Run("missing foods limit", func(t *testing.T) {
		check(admin, with(foods(egg), "maxMissingFoods", "1"), "Omelet: butter; ; ")
		check(admin, with(foods(egg), "maxMissingFoods", "0"))
		check(admin, with(foods(egg, butter), "maxMissingFoods", "0"), "Omelet: ; ; ")
		check(admin, with(foods(egg), "limit", "2"), "Omelet: butter; ; ", "Cake: flour,sugar,butter; ; ")
	})

	t.Run("substitutions", func(t *testing.T) {
		// The food's substitute covers butter in Omelet.
		check(admin, with(foods(egg, margarine), "maxMissingFoods", "2"), "Omelet: ; butter>margarine; ", "Cake: flour,sugar; butter>margarine; ")
		// With oil too, the Cake uses its own substitution.
		check(admin, with(foods(egg, margarine, oil), "maxMissingFoods", "2"), "Omelet: ; butter>margarine; ", "Cake: flour,sugar; butter>oil; ")
		// The food itself comes before a substitute.
		check(admin, with(foods(egg, margarine, butter), "maxMissingFoods", "0"), "Omelet: ; ; ")
		// A recipe can match through a substitute only.
		check(admin, foods(oatMilk), "Pancakes: flour,egg,sugar; milk>oat milk; ")
		check(admin, foods(margarine), "Omelet: egg; butter>margarine; ", "Cake: flour,egg,sugar; butter>margarine; ")
		off := with(foods(egg, margarine), "includeSubstitutions", "false")
		check(admin, with(off, "maxMissingFoods", "1"), "Omelet: butter; ; ")
		check(admin, with(foods(oatMilk), "includeSubstitutions", "false"))
	})

	t.Run("foods on hand", func(t *testing.T) {
		for _, id := range []string{flour, sugar, oatMilk} {
			admin.want(200, "PUT", "/api/v1/foods/"+id+"/on-hand", obj{"onHand": true}, nil)
		}
		// On-hand foods are not missing, but the recipe must use a food of the query.
		check(admin, foods(egg), "Pancakes: ; milk>oat milk; ", "Cake: butter; ; ", "Omelet: butter; ; ")
		check(admin, foods(rice), "Plain Rice: salt; ; ")
		check(admin, with(foods(egg), "includeFoodsOnHand", "false"),
			"Omelet: butter; ; ", "Cake: flour,sugar,butter; ; ", "Pancakes: flour,milk,sugar; ; ")
		// Without foods and tools, the on-hand foods are the query.
		check(admin, url.Values{}, "Pancakes: egg; milk>oat milk; ", "Cake: egg,butter; ; ")
		check(admin, url.Values{"includeFoodsOnHand": {"false"}})
		// Another household has its own list.
		check(joe, url.Values{})
		check(joe, foods(egg, butter), "Omelet: ; ; ", "Cake: flour,sugar; ; ", "Pancakes: flour,milk,sugar; ; ")
		for _, id := range []string{flour, sugar, oatMilk} {
			admin.want(200, "PUT", "/api/v1/foods/"+id+"/on-hand", obj{"onHand": false}, nil)
		}
	})

	t.Run("tools", func(t *testing.T) {
		// With tools only, each recipe is a candidate. Tools come first in the order.
		q := url.Values{"toolIds": {pan}}
		check(admin, q, "Notes Only: ; ; ", "Omelet: ; ; ", "Plain Rice: ; ; ", "Pancakes: ; ; whisk", "Cake: ; ; oven,whisk")
		check(admin, with(q, "maxMissingTools", "0"), "Notes Only: ; ; ", "Omelet: ; ; ", "Plain Rice: ; ; ")
		check(admin, with(q, "maxMissingTools", "1"), "Notes Only: ; ; ", "Omelet: ; ; ", "Plain Rice: ; ; ", "Pancakes: ; ; whisk")

		// Foods and tools together.
		both := with(foods(egg), "toolIds", whisk)
		check(admin, both, "Omelet: butter; ; pan", "Cake: flour,sugar,butter; ; oven", "Pancakes: flour,milk,sugar; ; pan")
		check(admin, with(with(foods(egg), "toolIds", pan, whisk), "maxMissingTools", "0"),
			"Omelet: butter; ; ", "Pancakes: flour,milk,sugar; ; ")

		// The tools of the household count when the query names a tool.
		admin.want(200, "PUT", "/api/v1/tools/"+oven+"/on-hand", obj{"onHand": true}, nil)
		check(admin, both, "Cake: flour,sugar,butter; ; ", "Omelet: butter; ; pan", "Pancakes: flour,milk,sugar; ; pan")
		check(admin, with(both, "includeToolsOnHand", "false"),
			"Omelet: butter; ; pan", "Cake: flour,sugar,butter; ; oven", "Pancakes: flour,milk,sugar; ; pan")
		check(joe, both, "Omelet: butter; ; pan", "Cake: flour,sugar,butter; ; oven", "Pancakes: flour,milk,sugar; ; pan")
		// Without a tool in the query, tools are not looked at.
		check(admin, foods(rice), "Plain Rice: salt; ; ")
	})

	t.Run("filter", func(t *testing.T) {
		check(admin, with(foods(egg), "filter", `tags.id = "`+quick+`"`), "Omelet: butter; ; ")
		check(admin, with(foods(egg), "filter", `name LIKE "%cake%"`), "Cake: flour,sugar,butter; ; ", "Pancakes: flour,milk,sugar; ; ")
		admin.want(422, "GET", "/api/v1/recipes/suggestions?"+with(foods(egg), "filter", "nope = 1").Encode(), nil, nil)
		// A bad filter is an error also when there is nothing to match.
		admin.want(422, "GET", "/api/v1/recipes/suggestions?filter=nope+%3D+1", nil, nil)
	})

	t.Run("bad requests", func(t *testing.T) {
		admin.want(422, "GET", "/api/v1/recipes/suggestions?foodIds=nope", nil, nil)
		admin.want(422, "GET", "/api/v1/recipes/suggestions?maxMissingFoods=-1", nil, nil)
		admin.want(422, "GET", "/api/v1/recipes/suggestions?limit=0", nil, nil)
		newClient(t, e.url).want(401, "GET", "/api/v1/recipes/suggestions", nil, nil)
	})

	t.Run("another group", func(t *testing.T) {
		// Our food ids find nothing in Eve's group, and hers find nothing in ours.
		check(eve, foods(egg, butter, flour))
		check(eve, foods(eveFood.ID), "Eve's Eggs: ; ; ")
		check(admin, foods(eveFood.ID))
		check(eve, url.Values{"toolIds": {pan}}, "Eve's Eggs: ; ; ")
	})
}
