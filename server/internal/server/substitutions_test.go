package server

import (
	"fmt"
	"testing"
)

type substitution struct {
	Food *struct{ ID, Name, PluralName string }
	Note string
}

// subs shows substitutions as "food name|note" to compare them.
func subs(in []substitution) []string {
	out := []string{}
	for _, s := range in {
		name := ""
		if s.Food != nil {
			name = s.Food.Name
		}
		out = append(out, name+"|"+s.Note)
	}
	return out
}

type subFood struct {
	ID, Name      string
	Aliases       []string
	OnHand        bool
	Substitutions []substitution
}

type subRecipe struct {
	ID          string
	Ingredients []struct {
		ID   string
		Unit *struct{ ID, Name string }
		Food *struct {
			ID, Name      string
			Substitutions []substitution
		}
		Substitutions []substitution
	}
}

func TestSubstitutionsAndMerges(t *testing.T) {
	e := newEnv(t, true)
	admin, _ := e.setup(t, "ben")
	ann, _ := e.join(t, admin, "ann") // no organize permission
	eve := newClient(t, e.url)        // another group
	eve.want(201, "POST", "/api/v1/auth/register", account("eve"), nil)

	food := func(c *client, body obj) subFood {
		t.Helper()
		var f subFood
		c.want(201, "POST", "/api/v1/foods", body, &f)
		return f
	}
	getFood := func(id string) subFood {
		t.Helper()
		var f subFood
		admin.want(200, "GET", "/api/v1/foods/"+id, nil, &f)
		return f
	}
	butter := food(admin, obj{"name": "butter"})
	margarine := food(admin, obj{"name": "margarine"})
	oil := food(admin, obj{"name": "oil", "pluralName": "oils", "aliases": []string{"vegetable oil"}})
	eveFood := food(eve, obj{"name": "salt"})

	t.Run("food substitutions", func(t *testing.T) {
		if butter.Substitutions == nil {
			t.Fatal("substitutions must not be null")
		}
		var f subFood
		admin.want(200, "PUT", "/api/v1/foods/"+butter.ID, obj{"name": "butter", "substitutions": []obj{
			{"foodId": margarine.ID, "note": " same amount "},
			{"note": "3/4 the amount of olive oil"},
			{"foodId": margarine.ID, "note": "named twice"},
			{"foodId": oil.ID},
		}}, &f)
		want := []string{"margarine|same amount", "|3/4 the amount of olive oil", "oil|"}
		if !eq(subs(f.Substitutions), want) {
			t.Fatalf("substitutions: %v", subs(f.Substitutions))
		}
		if f.Substitutions[2].Food.PluralName != "oils" {
			t.Fatalf("substitute food: %+v", f.Substitutions[2].Food)
		}
		// The list has them too.
		var page struct{ Items []subFood }
		admin.want(200, "GET", "/api/v1/foods?q=butter", nil, &page)
		if len(page.Items) == 0 || page.Items[0].ID != butter.ID || !eq(subs(page.Items[0].Substitutions), want) {
			t.Fatalf("list: %+v", page.Items)
		}

		admin.want(422, "PUT", "/api/v1/foods/"+butter.ID, obj{"name": "butter", "substitutions": []obj{{"foodId": butter.ID}}}, nil)
		admin.want(422, "PUT", "/api/v1/foods/"+butter.ID, obj{"name": "butter", "substitutions": []obj{{"note": "  "}}}, nil)
		admin.want(422, "PUT", "/api/v1/foods/"+butter.ID, obj{"name": "butter", "substitutions": []obj{{"foodId": eveFood.ID}}}, nil)
		// A request that fails changes nothing.
		if got := getFood(butter.ID); !eq(subs(got.Substitutions), want) {
			t.Fatalf("after bad requests: %v", subs(got.Substitutions))
		}

		// A replace without the field clears the list. A create can set it.
		admin.want(200, "PUT", "/api/v1/foods/"+butter.ID, obj{"name": "butter"}, &f)
		if len(getFood(butter.ID).Substitutions) != 0 {
			t.Fatal("substitutions were not cleared")
		}
		ghee := food(admin, obj{"name": "ghee", "substitutions": []obj{{"foodId": butter.ID}}})
		if !eq(subs(ghee.Substitutions), []string{"butter|"}) {
			t.Fatalf("create: %v", subs(ghee.Substitutions))
		}
		// Deleting the substitute removes the substitution.
		admin.want(204, "DELETE", "/api/v1/foods/"+ghee.ID, nil, nil)
	})

	t.Run("recipe line substitutions", func(t *testing.T) {
		admin.want(200, "PUT", "/api/v1/foods/"+butter.ID, obj{"name": "butter", "substitutions": []obj{{"foodId": margarine.ID}}}, nil)
		body := obj{"name": "Shortbread", "ingredients": []obj{
			{"foodId": butter.ID, "substitutions": []obj{{"foodId": oil.ID, "note": "use less"}, {"note": "coconut oil"}}},
			{"note": "a pinch of salt"},
		}}
		var r subRecipe
		ann.want(201, "POST", "/api/v1/recipes", body, &r)
		line := r.Ingredients[0]
		if !eq(subs(line.Substitutions), []string{"oil|use less", "|coconut oil"}) || !eq(subs(line.Food.Substitutions), []string{"margarine|"}) {
			t.Fatalf("line: %v food: %v", subs(line.Substitutions), subs(line.Food.Substitutions))
		}
		if r.Ingredients[1].Substitutions == nil {
			t.Fatal("substitutions must not be null")
		}

		bad := func(sub obj) obj {
			return obj{"name": "Shortbread", "ingredients": []obj{{"foodId": butter.ID, "substitutions": []obj{sub}}}}
		}
		ann.want(422, "PUT", "/api/v1/recipes/"+r.ID, bad(obj{"foodId": butter.ID}), nil)
		ann.want(422, "PUT", "/api/v1/recipes/"+r.ID, bad(obj{}), nil)
		ann.want(422, "PUT", "/api/v1/recipes/"+r.ID, bad(obj{"foodId": eveFood.ID}), nil)
		var again subRecipe
		ann.want(200, "GET", "/api/v1/recipes/"+r.ID, nil, &again)
		if len(again.Ingredients) != 2 || !eq(subs(again.Ingredients[0].Substitutions), []string{"oil|use less", "|coconut oil"}) {
			t.Fatalf("after bad requests: %+v", again.Ingredients)
		}

		// A save replaces the list of each line.
		var saved subRecipe
		ann.want(200, "PUT", "/api/v1/recipes/"+r.ID, obj{"name": "Shortbread", "ingredients": []obj{
			{"id": line.ID, "foodId": butter.ID, "substitutions": []obj{{"foodId": margarine.ID}}},
		}}, &saved)
		if saved.Ingredients[0].ID != line.ID || !eq(subs(saved.Ingredients[0].Substitutions), []string{"margarine|"}) {
			t.Fatalf("replace: %+v", saved.Ingredients)
		}
		ann.want(204, "DELETE", "/api/v1/recipes/"+r.ID, nil, nil)
		admin.want(200, "PUT", "/api/v1/foods/"+butter.ID, obj{"name": "butter"}, nil)
	})

	t.Run("merge foods", func(t *testing.T) {
		// "Scallion" goes into "green onion".
		scallion := food(admin, obj{"name": "Scallion", "pluralName": "scallions", "aliases": []string{"spring onion", "Green Onion"}})
		green := food(admin, obj{"name": "green onion", "aliases": []string{"salad onion"}})
		leek := food(admin, obj{"name": "leek"})
		chive := food(admin, obj{"name": "chive"})
		put := func(f subFood, list ...obj) {
			t.Helper()
			admin.want(200, "PUT", "/api/v1/foods/"+f.ID, obj{"name": f.Name, "pluralName": map[string]string{"Scallion": "scallions"}[f.Name], "aliases": f.Aliases, "substitutions": list}, nil)
		}
		put(scallion, obj{"foodId": leek.ID, "note": "from scallion"}, obj{"foodId": green.ID}, obj{"foodId": chive.ID}, obj{"note": "a note"})
		put(green, obj{"foodId": leek.ID, "note": "from green"}, obj{"foodId": scallion.ID})
		put(leek, obj{"foodId": scallion.ID})
		put(chive, obj{"foodId": scallion.ID}, obj{"foodId": green.ID, "note": "kept"})
		admin.want(200, "PUT", "/api/v1/foods/"+scallion.ID+"/on-hand", obj{"onHand": true}, nil)

		var r subRecipe
		admin.want(201, "POST", "/api/v1/recipes", obj{"name": "Pancakes", "ingredients": []obj{
			{"foodId": scallion.ID, "substitutions": []obj{{"foodId": green.ID}, {"foodId": leek.ID}}},
			{"foodId": leek.ID, "substitutions": []obj{{"foodId": scallion.ID, "note": "moved"}}},
			{"foodId": chive.ID, "substitutions": []obj{{"foodId": scallion.ID}, {"foodId": green.ID, "note": "kept"}}},
			{"foodId": green.ID, "substitutions": []obj{{"foodId": scallion.ID}}},
		}}, &r)

		merge := func(c *client, status int, from, into string, out any) {
			t.Helper()
			c.want(status, "POST", "/api/v1/foods/"+from+"/merge", obj{"intoId": into}, out)
		}
		merge(ann, 403, scallion.ID, green.ID, nil)
		merge(admin, 422, scallion.ID, scallion.ID, nil)
		merge(admin, 404, scallion.ID, eveFood.ID, nil)
		merge(admin, 404, eveFood.ID, green.ID, nil)
		merge(eve, 404, scallion.ID, green.ID, nil)
		merge(admin, 404, scallion.ID, "018f0000-0000-7000-8000-000000000000", nil)

		var out subFood
		merge(admin, 200, scallion.ID, green.ID, &out)
		if out.ID != green.ID || !out.OnHand {
			t.Fatalf("merged: %+v", out)
		}
		if !eq(out.Aliases, []string{"salad onion", "Scallion", "scallions", "spring onion"}) {
			t.Fatalf("aliases: %v", out.Aliases)
		}
		// Its own substitutions stay, then come the ones of the merged food.
		if !eq(subs(out.Substitutions), []string{"leek|from green", "chive|", "|a note"}) {
			t.Fatalf("substitutions: %v", subs(out.Substitutions))
		}
		admin.want(404, "GET", "/api/v1/foods/"+scallion.ID, nil, nil)
		if got := subs(getFood(leek.ID).Substitutions); !eq(got, []string{"green onion|"}) {
			t.Fatalf("leek: %v", got)
		}
		if got := subs(getFood(chive.ID).Substitutions); !eq(got, []string{"green onion|kept"}) {
			t.Fatalf("chive: %v", got)
		}

		var after subRecipe
		admin.want(200, "GET", "/api/v1/recipes/"+r.ID, nil, &after)
		in := after.Ingredients
		if len(in) != 4 || in[0].Food.ID != green.ID || in[0].ID != r.Ingredients[0].ID {
			t.Fatalf("lines: %+v", in)
		}
		got := fmt.Sprint(subs(in[0].Substitutions), subs(in[1].Substitutions), subs(in[2].Substitutions), subs(in[3].Substitutions))
		if got != "[leek|] [green onion|moved] [green onion|kept] []" {
			t.Fatalf("line substitutions: %s", got)
		}
		// The merged name still finds the food.
		var page struct{ Items []subFood }
		admin.want(200, "GET", "/api/v1/foods?q=scallion", nil, &page)
		if len(page.Items) == 0 || page.Items[0].ID != green.ID {
			t.Fatalf("search by old name: %+v", page.Items)
		}
		// The old name is free again.
		food(admin, obj{"name": "Scallion"})
	})

	t.Run("merge units", func(t *testing.T) {
		type unit struct {
			ID, Name string
			Aliases  []string
		}
		var tbsp, spoon, eveUnit unit
		admin.want(201, "POST", "/api/v1/units", obj{"name": "tablespoon", "pluralName": "tablespoons", "abbreviation": "tbsp", "aliases": []string{"T"}}, &tbsp)
		admin.want(201, "POST", "/api/v1/units", obj{"name": "Tbsp.", "abbreviation": "tbsp", "aliases": []string{"big spoon", "tablespoon"}}, &spoon)
		eve.want(201, "POST", "/api/v1/units", obj{"name": "dash"}, &eveUnit)
		var r subRecipe
		admin.want(201, "POST", "/api/v1/recipes", obj{"name": "Dressing", "ingredients": []obj{
			{"quantity": 2, "unitId": spoon.ID, "foodId": oil.ID},
			{"quantity": 1, "unitId": tbsp.ID, "note": "vinegar"},
		}}, &r)

		merge := func(c *client, status int, from, into string, out any) {
			t.Helper()
			c.want(status, "POST", "/api/v1/units/"+from+"/merge", obj{"intoId": into}, out)
		}
		merge(ann, 403, spoon.ID, tbsp.ID, nil)
		merge(admin, 422, spoon.ID, spoon.ID, nil)
		merge(admin, 404, spoon.ID, eveUnit.ID, nil)
		merge(admin, 404, eveUnit.ID, tbsp.ID, nil)

		var out unit
		merge(admin, 200, spoon.ID, tbsp.ID, &out)
		if out.ID != tbsp.ID || !eq(out.Aliases, []string{"T", "Tbsp.", "big spoon"}) {
			t.Fatalf("merged: %+v", out)
		}
		admin.want(404, "GET", "/api/v1/units/"+spoon.ID, nil, nil)
		var after subRecipe
		admin.want(200, "GET", "/api/v1/recipes/"+r.ID, nil, &after)
		if after.Ingredients[0].Unit == nil || after.Ingredients[0].Unit.ID != tbsp.ID || after.Ingredients[1].Unit.ID != tbsp.ID {
			t.Fatalf("lines: %+v", after.Ingredients)
		}
	})

	t.Run("recipe counts", func(t *testing.T) {
		type counted struct {
			ID, Name    string
			RecipeCount *int64
		}
		var tag, unused, category, tool counted
		admin.want(201, "POST", "/api/v1/tags", obj{"name": "Baking"}, &tag)
		admin.want(201, "POST", "/api/v1/tags", obj{"name": "Unused"}, &unused)
		admin.want(201, "POST", "/api/v1/categories", obj{"name": "Dessert"}, &category)
		admin.want(201, "POST", "/api/v1/tools", obj{"name": "Whisk"}, &tool)
		if tag.RecipeCount == nil || *tag.RecipeCount != 0 || tool.RecipeCount == nil {
			t.Fatalf("new: %+v %+v", tag, tool)
		}
		var one, two struct{ ID string }
		admin.want(201, "POST", "/api/v1/recipes", obj{"name": "Cake", "tagIds": []string{tag.ID}, "categoryIds": []string{category.ID}, "toolIds": []string{tool.ID}}, &one)
		ann.want(201, "POST", "/api/v1/recipes", obj{"name": "Pie", "tagIds": []string{tag.ID}}, &two)

		count := func(path, id string) int64 {
			t.Helper()
			var item counted
			admin.want(200, "GET", path+"/"+id, nil, &item)
			var page struct{ Items []counted }
			admin.want(200, "GET", path+"?limit=200", nil, &page)
			for _, p := range page.Items {
				if p.ID == id {
					if *p.RecipeCount != *item.RecipeCount {
						t.Fatalf("%s: list says %d, item says %d", path, *p.RecipeCount, *item.RecipeCount)
					}
					return *item.RecipeCount
				}
			}
			t.Fatalf("%s: %s is not in the list", path, id)
			return 0
		}
		if a, b, c, d := count("/api/v1/tags", tag.ID), count("/api/v1/tags", unused.ID), count("/api/v1/categories", category.ID), count("/api/v1/tools", tool.ID); a != 2 || b != 0 || c != 1 || d != 1 {
			t.Fatalf("counts: %d %d %d %d", a, b, c, d)
		}
		// A rename and the on-hand call return the count too.
		var renamed counted
		admin.want(200, "PUT", "/api/v1/tags/"+tag.ID, obj{"name": "Bakes"}, &renamed)
		if *renamed.RecipeCount != 2 {
			t.Fatalf("rename: %+v", renamed)
		}
		admin.want(200, "PUT", "/api/v1/tools/"+tool.ID+"/on-hand", obj{"onHand": true}, &renamed)
		if *renamed.RecipeCount != 1 {
			t.Fatalf("on hand: %+v", renamed)
		}
		admin.want(204, "DELETE", "/api/v1/recipes/"+two.ID, nil, nil)
		if n := count("/api/v1/tags", tag.ID); n != 1 {
			t.Fatalf("after delete: %d", n)
		}
	})
}
