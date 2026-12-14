package server

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"
)

type shopItem struct {
	ID       string
	Position int
	Checked  bool
	Quantity float64
	Unit     *struct{ ID, Name string }
	Food     *struct{ ID, Name string }
	Note     string
	LabelID  string
	// OwnLabelID is the label that a person gave to the item.
	OwnLabelID string
	Recipes    []struct {
		RecipeID        string
		Quantity, Scale float64
		Note            string
	}
}

type shopList struct {
	ID      string
	Name    string
	Items   []shopItem
	Recipes []struct {
		Recipe recipeRef
		Scale  float64
	}
	Labels    []struct{ ID, Name string }
	CreatedBy string
}

// text gives the items of a list as text, in their order: "2 cup milk (whole)".
func (l shopList) text() string {
	var parts []string
	for _, it := range l.Items {
		var words []string
		if it.Checked {
			words = append(words, "[x]")
		}
		if it.Quantity != 0 {
			words = append(words, fmt.Sprint(math.Round(it.Quantity*1000)/1000))
		}
		if it.Unit != nil {
			words = append(words, it.Unit.Name)
		}
		if it.Food != nil {
			words = append(words, it.Food.Name)
		}
		if it.Note != "" {
			words = append(words, "("+it.Note+")")
		}
		parts = append(parts, strings.Join(words, " "))
	}
	return strings.Join(parts, ", ")
}

func (l shopList) item(t *testing.T, name string) shopItem {
	t.Helper()
	for _, it := range l.Items {
		if (it.Food != nil && it.Food.Name == name) || (it.Food == nil && it.Note == name) {
			return it
		}
	}
	t.Fatalf("the list has no item %q: %s", name, l.text())
	return shopItem{}
}

// batches gives the recipes of a list as text: "Pancakes x2, Soup x1".
func (l shopList) batches() string {
	var parts []string
	for _, r := range l.Recipes {
		parts = append(parts, fmt.Sprintf("%s x%v", r.Recipe.Name, r.Scale))
	}
	return strings.Join(parts, ", ")
}

func TestShoppingLists(t *testing.T) {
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
	dairy := create(admin, "/api/v1/labels", obj{"name": "Dairy"})
	produce := create(admin, "/api/v1/labels", obj{"name": "Produce"})
	bakery := create(admin, "/api/v1/labels", obj{"name": "Bakery"})
	cup := create(admin, "/api/v1/units", obj{"name": "cup", "standardQuantity": 1, "standardUnit": "cup"})
	ml := create(admin, "/api/v1/units", obj{"name": "ml", "standardQuantity": 1, "standardUnit": "milliliter"})
	gram := create(admin, "/api/v1/units", obj{"name": "g", "standardQuantity": 1, "standardUnit": "gram"})
	can := create(admin, "/api/v1/units", obj{"name": "can"})
	milk := create(admin, "/api/v1/foods", obj{"name": "milk", "labelId": dairy})
	onion := create(admin, "/api/v1/foods", obj{"name": "onion", "labelId": produce})
	flour := create(admin, "/api/v1/foods", obj{"name": "flour"})
	tomato := create(admin, "/api/v1/foods", obj{"name": "tomato", "labelId": produce})
	salt := create(admin, "/api/v1/foods", obj{"name": "salt"})
	evesFood := create(eve, "/api/v1/foods", obj{"name": "kale"})
	evesLabel := create(eve, "/api/v1/labels", obj{"name": "Greens"})

	lists := "/api/v1/shopping-lists"
	newList := func(c *client, name string) shopList {
		t.Helper()
		var out shopList
		c.want(201, "POST", lists, obj{"name": name}, &out)
		return out
	}
	get := func(c *client, id string) shopList {
		t.Helper()
		var out shopList
		c.want(200, "GET", lists+"/"+id, nil, &out)
		return out
	}
	add := func(c *client, id string, items ...obj) shopList {
		t.Helper()
		var out shopList
		c.want(200, "POST", lists+"/"+id+"/items", obj{"items": items}, &out)
		return out
	}
	// do gives the answer in a new variable: a decode into a variable that
	// has values keeps the fields that the answer does not have.
	do := func(c *client, method, path string, body any) shopList {
		t.Helper()
		var out shopList
		c.want(200, method, path, body, &out)
		return out
	}
	check := func(c *client, id string, checked bool, itemIDs ...string) shopList {
		t.Helper()
		body := obj{"checked": checked}
		if itemIDs != nil {
			body["itemIds"] = itemIDs
		}
		var out shopList
		c.want(200, "PUT", lists+"/"+id+"/checked", body, &out)
		return out
	}

	t.Run("sign-in is necessary", func(t *testing.T) {
		anon.want(401, "GET", lists, nil, nil)
		anon.want(401, "POST", lists, obj{"name": "Mine"}, nil)
	})

	t.Run("lists", func(t *testing.T) {
		var all struct {
			Items []struct {
				ID, Name             string
				ItemCount, OpenCount int
			}
		}
		admin.want(200, "GET", lists, nil, &all)
		if len(all.Items) != 0 {
			t.Fatalf("a new household has %d lists", len(all.Items))
		}
		list := newList(admin, "  Saturday market ")
		if list.Name != "Saturday market" || list.CreatedBy != adminMe.ID || list.Items == nil || len(list.Items) != 0 {
			t.Errorf("new list: %+v", list)
		}
		// All labels of the group come with the list, by name.
		if len(list.Labels) != 3 || list.Labels[0].Name != "Bakery" || list.Labels[2].Name != "Produce" {
			t.Errorf("labels: %+v", list.Labels)
		}
		admin.want(422, "POST", lists, obj{"name": "   "}, nil)
		admin.want(422, "POST", lists, obj{}, nil)

		// The household shares its lists.
		renamed := do(ann, "PUT", lists+"/"+list.ID, obj{"name": "Market"})
		if renamed.Name != "Market" {
			t.Errorf("renamed: %+v", renamed)
		}
		ann.want(422, "PUT", lists+"/"+list.ID, obj{"name": " "}, nil)
		second := newList(ann, "Hardware shop")
		add(ann, second.ID, obj{"note": "nails"}, obj{"note": "glue"})
		check(ann, second.ID, true, get(ann, second.ID).item(t, "glue").ID)
		admin.want(200, "GET", lists, nil, &all)
		if len(all.Items) != 2 || all.Items[0].Name != "Hardware shop" || all.Items[0].ItemCount != 2 || all.Items[0].OpenCount != 1 || all.Items[1].Name != "Market" {
			t.Errorf("lists: %+v", all.Items)
		}

		// Other households and groups do not see the lists.
		for _, c := range []*client{joe, eve} {
			c.want(200, "GET", lists, nil, &all)
			if len(all.Items) != 0 {
				t.Errorf("another household sees %d lists", len(all.Items))
			}
			c.want(404, "GET", lists+"/"+list.ID, nil, nil)
			c.want(404, "PUT", lists+"/"+list.ID, obj{"name": "Mine now"}, nil)
			c.want(404, "DELETE", lists+"/"+list.ID, nil, nil)
			c.want(404, "POST", lists+"/"+list.ID+"/items", obj{"items": []obj{{"note": "x"}}}, nil)
			c.want(404, "PUT", lists+"/"+list.ID+"/checked", obj{"checked": true}, nil)
			c.want(404, "DELETE", lists+"/"+list.ID+"/checked-items", nil, nil)
			c.want(404, "PUT", lists+"/"+list.ID+"/order", obj{"itemIds": []string{list.ID}}, nil)
			c.want(404, "PUT", lists+"/"+list.ID+"/label-order", obj{"labelIds": []string{}}, nil)
			c.want(404, "POST", lists+"/"+list.ID+"/recipes", obj{"recipes": []obj{{"recipeId": list.ID}}}, nil)
			c.want(404, "DELETE", lists+"/"+list.ID+"/recipes/"+list.ID, nil, nil)
		}

		admin.want(204, "DELETE", lists+"/"+second.ID, nil, nil)
		admin.want(404, "GET", lists+"/"+second.ID, nil, nil)
		admin.want(404, "DELETE", lists+"/"+second.ID, nil, nil)
		admin.want(204, "DELETE", lists+"/"+list.ID, nil, nil)
	})

	t.Run("items merge", func(t *testing.T) {
		list := newList(admin, "Merge")
		got := add(admin, list.ID,
			obj{"foodId": milk, "quantity": 1, "unitId": cup, "note": "whole"},
			obj{"note": "Paper towels"},
			obj{"foodId": onion, "quantity": 2},
		)
		if got.text() != "1 cup milk (whole), (Paper towels), 2 onion" {
			t.Fatalf("list: %s", got.text())
		}
		m := got.item(t, "milk")
		if m.LabelID != dairy || m.OwnLabelID != "" || got.item(t, "onion").LabelID != produce || got.item(t, "Paper towels").LabelID != "" {
			t.Errorf("labels of the items: %+v", got.Items)
		}

		// The same food in a unit that converts, and the same note in other letters.
		got = add(ann, list.ID,
			obj{"foodId": milk, "quantity": 100, "unitId": ml},
			obj{"note": "paper towels", "quantity": 2},
			obj{"foodId": onion, "quantity": 1, "note": "red"},
			obj{"foodId": milk, "quantity": 1, "unitId": can},
			obj{"foodId": milk, "quantity": 50, "unitId": gram},
		)
		if got.text() != "1.423 cup milk (whole), 2 (Paper towels), 3 onion (red), 1 can milk, 50 g milk" {
			t.Errorf("list: %s", got.text())
		}
		if got.item(t, "milk").ID != m.ID {
			t.Error("the merged item has a new id")
		}

		// A checked item does not merge. When it is not checked any more, it does.
		onionID := got.item(t, "onion").ID
		got = check(admin, list.ID, true, onionID)
		got = add(admin, list.ID, obj{"foodId": onion, "quantity": 4})
		if got.text() != "1.423 cup milk (whole), 2 (Paper towels), [x] 3 onion (red), 1 can milk, 50 g milk, 4 onion" {
			t.Errorf("with a checked item: %s", got.text())
		}
		got = check(admin, list.ID, false, onionID)
		if got.text() != "1.423 cup milk (whole), 2 (Paper towels), 1 can milk, 50 g milk, 7 onion (red)" {
			t.Errorf("after the uncheck: %s", got.text())
		}

		// A change that makes an item the same thing as another one merges the two.
		var changed shopList
		grams := got.Items[3]
		changed = do(admin, "PUT", lists+"/"+list.ID+"/items/"+grams.ID, obj{"foodId": milk, "quantity": 2, "unitId": can, "note": "condensed"})
		if changed.text() != "1.423 cup milk (whole), 2 (Paper towels), 3 can milk (condensed), 7 onion (red)" {
			t.Errorf("after the change: %s", changed.text())
		}
		admin.want(404, "PUT", lists+"/"+list.ID+"/items/"+grams.ID, obj{"note": "gone"}, nil)
	})

	t.Run("items that are not valid", func(t *testing.T) {
		list := newList(admin, "Not valid")
		for name, item := range map[string]obj{
			"no food and no note":                  {"quantity": 2},
			"an empty note":                        {"note": "   "},
			"a quantity below 0":                   {"note": "x", "quantity": -1},
			"a food of a group that is not yours":  {"foodId": evesFood},
			"a label of a group that is not yours": {"note": "x", "labelId": evesLabel},
			"a unit that does not exist":           {"note": "x", "unitId": list.ID},
			"a note that is too long":              {"note": strings.Repeat("n", 1001)},
		} {
			if got := admin.call("POST", lists+"/"+list.ID+"/items", obj{"items": []obj{item}}, nil); got != 422 {
				t.Errorf("%s: status %d, want 422", name, got)
			}
		}
		admin.want(422, "POST", lists+"/"+list.ID+"/items", obj{"items": []obj{}}, nil)
		// One bad item stops the whole request.
		admin.want(422, "POST", lists+"/"+list.ID+"/items", obj{"items": []obj{{"note": "good"}, {"foodId": evesFood}}}, nil)
		if got := get(admin, list.ID); len(got.Items) != 0 {
			t.Errorf("the list has items: %s", got.text())
		}
		got := add(admin, list.ID, obj{"note": "good"})
		admin.want(422, "PUT", lists+"/"+list.ID+"/items/"+got.Items[0].ID, obj{"quantity": 1}, nil)
		admin.want(404, "PUT", lists+"/"+list.ID+"/items/"+list.ID, obj{"note": "x"}, nil)
		admin.want(404, "DELETE", lists+"/"+list.ID+"/items/"+list.ID, nil, nil)
		// An item of another list is not an item of this list.
		second := add(admin, newList(admin, "Second").ID, obj{"note": "there"})
		admin.want(404, "PUT", lists+"/"+list.ID+"/items/"+second.Items[0].ID, obj{"note": "moved"}, nil)
		admin.want(404, "DELETE", lists+"/"+list.ID+"/items/"+second.Items[0].ID, nil, nil)
		if got := check(admin, list.ID, true, second.Items[0].ID); got.Items[0].Checked || get(admin, second.ID).Items[0].Checked {
			t.Error("a check reached an item of another list")
		}
	})

	t.Run("change, check and remove items", func(t *testing.T) {
		list := newList(admin, "Changes")
		got := add(admin, list.ID, obj{"foodId": flour, "quantity": 500, "unitId": gram}, obj{"note": "soap"}, obj{"note": "sponge"}, obj{"foodId": salt})
		f := got.item(t, "flour")
		if f.LabelID != "" {
			t.Errorf("flour has a label: %+v", f)
		}
		// A label of its own, and then the label of the food again.
		var changed shopList
		changed = do(ann, "PUT", lists+"/"+list.ID+"/items/"+f.ID, obj{"foodId": flour, "quantity": 1, "labelId": bakery, "note": "wholemeal", "checked": true})
		f = changed.item(t, "flour")
		if f.LabelID != bakery || f.OwnLabelID != bakery || f.Unit != nil || f.Quantity != 1 || f.Note != "wholemeal" || !f.Checked {
			t.Errorf("changed item: %+v", f)
		}
		changed = do(ann, "PUT", lists+"/"+list.ID+"/items/"+f.ID, obj{"foodId": milk})
		if f = changed.item(t, "milk"); f.LabelID != dairy || f.OwnLabelID != "" || f.Quantity != 0 || f.Note != "" || f.Checked {
			t.Errorf("changed again: %+v", f)
		}

		// All items, and then some.
		if got = check(admin, list.ID, true); got.text() != "[x] milk, [x] (soap), [x] (sponge), [x] salt" {
			t.Errorf("all checked: %s", got.text())
		}
		got = check(admin, list.ID, false, got.item(t, "soap").ID, list.ID)
		if got.text() != "[x] milk, (soap), [x] (sponge), [x] salt" {
			t.Errorf("one unchecked: %s", got.text())
		}
		got = do(admin, "DELETE", lists+"/"+list.ID+"/items/"+got.item(t, "salt").ID, nil)
		got = do(admin, "DELETE", lists+"/"+list.ID+"/checked-items", nil)
		if got.text() != "(soap)" {
			t.Errorf("after the removals: %s", got.text())
		}
		if got = check(admin, list.ID, false); got.text() != "(soap)" {
			t.Errorf("all unchecked: %s", got.text())
		}
	})

	t.Run("order of items and labels", func(t *testing.T) {
		list := newList(admin, "Order")
		got := add(admin, list.ID, obj{"note": "a"}, obj{"note": "b"}, obj{"note": "c"}, obj{"note": "d"})
		ids := func(names ...string) []string {
			out := make([]string, len(names))
			for i, n := range names {
				out[i] = got.item(t, n).ID
			}
			return out
		}
		var out shopList
		// Two items change places, and the others stay.
		out = do(ann, "PUT", lists+"/"+list.ID+"/order", obj{"itemIds": ids("d", "b")})
		if out.text() != "(a), (d), (c), (b)" {
			t.Errorf("after the first order: %s", out.text())
		}
		out = do(admin, "PUT", lists+"/"+list.ID+"/order", obj{"itemIds": append(ids("c", "b", "a", "d"), list.ID)})
		if out.text() != "(c), (b), (a), (d)" {
			t.Errorf("after the second order: %s", out.text())
		}
		admin.want(422, "PUT", lists+"/"+list.ID+"/order", obj{"itemIds": ids("a", "a")}, nil)
		// A new item goes to the end.
		if out = add(admin, list.ID, obj{"note": "e"}); out.text() != "(c), (b), (a), (d), (e)" {
			t.Errorf("with a new item: %s", out.text())
		}

		labels := func(l shopList) string {
			var names []string
			for _, lb := range l.Labels {
				names = append(names, lb.Name)
			}
			return strings.Join(names, ", ")
		}
		out = do(admin, "PUT", lists+"/"+list.ID+"/label-order", obj{"labelIds": []string{produce, dairy}})
		if labels(out) != "Produce, Dairy, Bakery" {
			t.Errorf("labels: %s", labels(out))
		}
		// The order is for this list only.
		if l := newList(admin, "Other order"); labels(l) != "Bakery, Dairy, Produce" {
			t.Errorf("labels of another list: %s", labels(l))
		}
		admin.want(422, "PUT", lists+"/"+list.ID+"/label-order", obj{"labelIds": []string{produce, produce}}, nil)
		admin.want(422, "PUT", lists+"/"+list.ID+"/label-order", obj{"labelIds": []string{produce, evesLabel}}, nil)
		if labels(get(admin, list.ID)) != "Produce, Dairy, Bakery" {
			t.Error("a refused order changed the labels")
		}
		// A deleted label goes off the list.
		admin.want(204, "DELETE", "/api/v1/labels/"+produce, nil, nil)
		if l := get(admin, list.ID); labels(l) != "Dairy, Bakery" {
			t.Errorf("labels after the delete: %s", labels(l))
		}
		out = do(admin, "PUT", lists+"/"+list.ID+"/label-order", obj{"labelIds": []string{}})
		if labels(out) != "Bakery, Dairy" {
			t.Errorf("labels by name: %s", labels(out))
		}
	})

	t.Run("recipes", func(t *testing.T) {
		stock := create(admin, "/api/v1/recipes", obj{"name": "Stock", "ingredients": []obj{
			{"quantity": 1, "foodId": onion},
			{"quantity": 500, "unitId": ml, "foodId": milk},
		}})
		var soup struct {
			ID          string
			Ingredients []struct {
				ID   string
				Food *struct{ ID string }
				Note string
			}
		}
		admin.want(201, "POST", "/api/v1/recipes", obj{"name": "Soup", "ingredients": []obj{
			{"quantity": 2, "foodId": tomato, "note": "ripe"},
			{"quantity": 1, "foodId": tomato, "note": "for the top"},
			{"quantity": 1, "unitId": cup, "foodId": milk},
			{"foodId": salt},
			{"note": "a little love"},
			{"originalText": "pepper, if you like"},
			{"title": "A heading only"},
			{"quantity": 2, "recipeId": stock},
		}}, &soup)
		// A recipe of another household of the group is good too.
		pie := create(joe, "/api/v1/recipes", obj{"name": "Pie", "ingredients": []obj{{"quantity": 3, "foodId": tomato}}})
		evesRecipe := create(eve, "/api/v1/recipes", obj{"name": "Eve's salad"})
		admin.want(200, "PUT", "/api/v1/foods/"+salt+"/on-hand", obj{"onHand": true}, nil)

		list := newList(admin, "Recipes")
		recipes := lists + "/" + list.ID + "/recipes"
		add(admin, list.ID, obj{"foodId": tomato, "quantity": 1})

		var got shopList
		got = do(ann, "POST", recipes, obj{"recipes": []obj{{"recipeId": soup.ID, "scale": 2}}})
		// 1 tomato on the list, and 2 batches of 3. The salt is on hand. For each
		// batch, the stock gives 2 onions and 1000 ml milk, next to the 1 cup of the soup.
		want := "7 tomato (ripe | for the top), 10.454 cup milk, (a little love), (pepper, if you like), 4 onion"
		if got.text() != want || got.batches() != "Soup x2" {
			t.Fatalf("list: %s; recipes: %s", got.text(), got.batches())
		}
		tom := got.item(t, "tomato")
		if len(tom.Recipes) != 1 || tom.Recipes[0].RecipeID != soup.ID || tom.Recipes[0].Quantity != 3 || tom.Recipes[0].Scale != 2 || tom.Recipes[0].Note != "ripe | for the top" {
			t.Errorf("the part of the tomato: %+v", tom.Recipes)
		}

		// A second recipe, and the first one a second time.
		got = do(admin, "POST", recipes, obj{"recipes": []obj{{"recipeId": pie}, {"recipeId": soup.ID}}})
		if tom = got.item(t, "tomato"); tom.Quantity != 13 || len(tom.Recipes) != 2 || got.batches() != "Pie x1, Soup x3" {
			t.Errorf("tomato: %+v; recipes: %s", tom, got.batches())
		}

		// A checked item does not count for the batches, and stays when the recipe goes.
		got = check(admin, list.ID, true, got.item(t, "onion").ID)
		got = do(admin, "DELETE", recipes+"/"+soup.ID+"?batches=1", nil)
		want = "10 tomato (ripe | for the top), 10.454 cup milk, (a little love), (pepper, if you like), [x] 6 onion"
		if got.text() != want || got.batches() != "Pie x1, Soup x2" {
			t.Errorf("after one batch less: %s; recipes: %s", got.text(), got.batches())
		}
		got = do(admin, "DELETE", recipes+"/"+soup.ID, nil)
		if got.text() != "4 tomato (ripe | for the top), [x] 6 onion" || got.batches() != "Pie x1, Soup x0" {
			t.Errorf("after the soup: %s; recipes: %s", got.text(), got.batches())
		}
		// No item that is not checked has the soup now.
		admin.want(404, "DELETE", recipes+"/"+soup.ID, nil, nil)
		// The checked item brings the recipe back when it is not checked any more.
		if got = check(admin, list.ID, false); got.batches() != "Pie x1, Soup x3" {
			t.Errorf("recipes after the uncheck: %s", got.batches())
		}
		got = do(admin, "DELETE", recipes+"/"+soup.ID, nil)
		got = do(admin, "DELETE", recipes+"/"+pie, nil)
		if got.text() != "1 tomato (ripe | for the top)" || got.batches() != "" {
			t.Errorf("after all recipes: %s; recipes: %s", got.text(), got.batches())
		}

		// Named lines: the salt is on hand, but a person asked for it.
		var saltLine, loveLine string
		for _, ing := range soup.Ingredients {
			switch {
			case ing.Food != nil && ing.Food.ID == salt:
				saltLine = ing.ID
			case ing.Note == "a little love":
				loveLine = ing.ID
			}
		}
		got = do(admin, "POST", recipes, obj{"recipes": []obj{{"recipeId": soup.ID, "ingredientIds": []string{saltLine, loveLine}}}})
		if got.text() != "1 tomato (ripe | for the top), salt, (a little love)" || got.batches() != "Soup x1" {
			t.Errorf("named lines: %s; recipes: %s", got.text(), got.batches())
		}
		got = do(admin, "POST", recipes, obj{"recipes": []obj{{"recipeId": soup.ID, "ingredientIds": []string{}}}})
		if got.text() != "1 tomato (ripe | for the top), salt, (a little love)" {
			t.Errorf("no lines: %s", got.text())
		}

		for name, body := range map[string]obj{
			"no recipes":                   {"recipes": []obj{}},
			"a recipe that does not exist": {"recipes": []obj{{"recipeId": list.ID}}},
			"a recipe of another group":    {"recipes": []obj{{"recipeId": evesRecipe}}},
			"a scale of 0":                 {"recipes": []obj{{"recipeId": pie, "scale": 0}}},
			"a scale below 0":              {"recipes": []obj{{"recipeId": pie, "scale": -1}}},
		} {
			if status := admin.call("POST", recipes, body, nil); status != 422 {
				t.Errorf("%s: status %d, want 422", name, status)
			}
		}

		// The lines of recipes, for a person who chooses lines.
		var lines struct {
			Items []struct {
				Recipe struct{ ID, Name string }
				Lines  []struct {
					ID       string
					Quantity float64
					Unit     *struct{ Name string }
					Food     *struct{ Name string }
					Note     string
					Recipe   *struct{ ID, Name string }
					OnHand   bool
				}
			}
		}
		// The order is the order of the ids. A recipe is there one time, and
		// a recipe of another group is not there.
		ann.want(200, "GET", lists+"/recipe-lines?recipeIds="+pie+"&recipeIds="+soup.ID+"&recipeIds="+pie+"&recipeIds="+evesRecipe, nil, &lines)
		if len(lines.Items) != 2 || lines.Items[0].Recipe.Name != "Pie" || lines.Items[1].Recipe.ID != soup.ID {
			t.Fatalf("recipes with lines: %+v", lines.Items)
		}
		var texts []string
		for _, l := range lines.Items[1].Lines {
			text := fmt.Sprint(l.Quantity)
			if l.Unit != nil {
				text += " " + l.Unit.Name
			}
			if l.Food != nil {
				text += " " + l.Food.Name
			}
			if l.Recipe != nil {
				text += " recipe " + l.Recipe.Name
			}
			if l.Note != "" {
				text += " (" + l.Note + ")"
			}
			if l.OnHand {
				text += " on hand"
			}
			texts = append(texts, text)
		}
		// The line that is only a heading cannot go on a list.
		want = "2 tomato (ripe); 1 tomato (for the top); 1 cup milk; 0 salt on hand; 0 (a little love); 0 (pepper, if you like); 2 recipe Stock"
		if got := strings.Join(texts, "; "); got != want {
			t.Errorf("lines of the soup:\n got %s\nwant %s", got, want)
		}
		if lines.Items[1].Lines[3].ID != saltLine {
			t.Errorf("the id of the salt line: %s, want %s", lines.Items[1].Lines[3].ID, saltLine)
		}
		// On hand is for the household: the other household does not have the salt.
		joe.want(200, "GET", lists+"/recipe-lines?recipeIds="+soup.ID, nil, &lines)
		if len(lines.Items) != 1 || len(lines.Items[0].Lines) != 7 || lines.Items[0].Lines[3].OnHand {
			t.Errorf("lines for the other household: %+v", lines.Items)
		}
		eve.want(200, "GET", lists+"/recipe-lines?recipeIds="+soup.ID, nil, &lines)
		if len(lines.Items) != 0 {
			t.Errorf("another group has the lines: %+v", lines.Items)
		}
		admin.want(422, "GET", lists+"/recipe-lines", nil, nil)
		admin.want(422, "GET", lists+"/recipe-lines?recipeIds=soup", nil, nil)

		// A deleted recipe leaves its items, without their parts.
		admin.want(204, "DELETE", "/api/v1/recipes/"+soup.ID, nil, nil)
		got = get(admin, list.ID)
		if got.text() != "1 tomato (ripe | for the top), salt, (a little love)" || got.batches() != "" || len(got.item(t, "salt").Recipes) != 0 {
			t.Errorf("after the recipe is deleted: %s; recipes: %s", got.text(), got.batches())
		}
	})

	t.Run("deleted and merged foods and units", func(t *testing.T) {
		list := newList(admin, "Foods")
		leek := create(admin, "/api/v1/foods", obj{"name": "leek"})
		leeks := create(admin, "/api/v1/foods", obj{"name": "leeks"})
		bunch := create(admin, "/api/v1/units", obj{"name": "bunch"})
		got := add(admin, list.ID,
			obj{"foodId": leek, "quantity": 1, "unitId": bunch},
			obj{"foodId": leeks, "quantity": 2, "note": "thin"},
		)
		// The merge of two foods moves the items to the food that stays.
		admin.want(200, "POST", "/api/v1/foods/"+leeks+"/merge", obj{"intoId": leek}, nil)
		if got = get(admin, list.ID); got.text() != "1 bunch leek, 2 leek (thin)" {
			t.Errorf("after the merge of the foods: %s", got.text())
		}
		// The merge of two units too.
		bundle := create(admin, "/api/v1/units", obj{"name": "bundle"})
		admin.want(200, "POST", "/api/v1/units/"+bunch+"/merge", obj{"intoId": bundle}, nil)
		if got = get(admin, list.ID); got.text() != "1 bundle leek, 2 leek (thin)" {
			t.Errorf("after the merge of the units: %s", got.text())
		}
		bunch = bundle
		admin.want(204, "DELETE", "/api/v1/units/"+bunch, nil, nil)
		if got = get(admin, list.ID); got.text() != "1 leek, 2 leek (thin)" {
			t.Errorf("after the unit is deleted: %s", got.text())
		}
		// An item without a note keeps the name of a deleted food.
		admin.want(204, "DELETE", "/api/v1/foods/"+leek, nil, nil)
		if got = get(admin, list.ID); got.text() != "1 (leek), 2 (thin)" {
			t.Errorf("after the food is deleted: %s", got.text())
		}
	})

	t.Run("two people at the same time", func(t *testing.T) {
		list := newList(admin, "Together")
		const each = 10
		var wg sync.WaitGroup
		statuses := make(chan int, 2*each)
		for _, c := range []*client{admin, ann} {
			for range each {
				wg.Add(1)
				go func() {
					defer wg.Done()
					statuses <- c.call("POST", lists+"/"+list.ID+"/items", obj{"items": []obj{{"foodId": milk, "quantity": 1, "unitId": cup}}}, nil)
				}()
			}
		}
		wg.Wait()
		close(statuses)
		for status := range statuses {
			if status != 200 {
				t.Errorf("status %d", status)
			}
		}
		// Each request found the item of the request before it.
		if got := get(admin, list.ID); got.text() != "20 cup milk" {
			t.Errorf("list: %s", got.text())
		}
	})

	t.Run("limits", func(t *testing.T) {
		list := newList(admin, "Limits")
		batch := func(from, n int) []obj {
			items := make([]obj, n)
			for i := range items {
				items[i] = obj{"note": fmt.Sprintf("item %d", from+i)}
			}
			return items
		}
		for i := 0; i < 5; i++ {
			add(admin, list.ID, batch(i*200, 200)...)
		}
		admin.want(409, "POST", lists+"/"+list.ID+"/items", obj{"items": batch(1000, 1)}, nil)
		// An item that merges is not one more item.
		if got := add(admin, list.ID, obj{"note": "item 7", "quantity": 2}); len(got.Items) != 1000 || got.item(t, "item 7").Quantity != 2 {
			t.Errorf("%d items", len(got.Items))
		}
		admin.want(422, "POST", lists+"/"+list.ID+"/items", obj{"items": batch(0, 201)}, nil)
	})

	t.Run("a deleted household takes its lists with it", func(t *testing.T) {
		list := newList(joe, "Joe's list")
		add(joe, list.ID, obj{"foodId": milk, "quantity": 1})
		if _, err := e.pool.Exec(t.Context(), "DELETE FROM users WHERE household_id = $1", other.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := e.pool.Exec(t.Context(), "DELETE FROM households WHERE id = $1", other.ID); err != nil {
			t.Fatal(err)
		}
		var n int
		if err := e.pool.QueryRow(t.Context(), "SELECT count(*) FROM shopping_lists WHERE id = $1", list.ID).Scan(&n); err != nil || n != 0 {
			t.Errorf("%d lists of the deleted household, error %v", n, err)
		}
	})
}
