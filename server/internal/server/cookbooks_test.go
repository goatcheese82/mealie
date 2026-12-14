package server

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
)

type cookbook struct {
	ID, Name, Slug, Description, Filter string
	Public                              bool
	Position                            int
	Household                           struct{ ID, Name string }
	CanEdit                             bool
}

func TestCookbooks(t *testing.T) {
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
	create(admin, "/api/v1/recipes", obj{"name": "Tomato soup", "tagIds": []string{quick}})
	create(admin, "/api/v1/recipes", obj{"name": "Bean stew"})
	create(admin, "/api/v1/recipes", obj{"name": "Lemon cake", "tagIds": []string{sweet, quick}})
	create(joe, "/api/v1/recipes", obj{"name": "Joe's pie", "tagIds": []string{sweet}})
	create(eve, "/api/v1/recipes", obj{"name": "Eve's salad"})

	const books = "/api/v1/cookbooks"
	// Each call decodes into a new value, so a field that an answer does not have is empty.
	do := func(c *client, status int, method, path string, body any) cookbook {
		t.Helper()
		var out cookbook
		c.want(status, method, path, body, &out)
		return out
	}
	list := func(c *client) []cookbook {
		t.Helper()
		var out struct{ Items []cookbook }
		c.want(200, "GET", books, nil, &out)
		return out.Items
	}
	names := func(items []cookbook) string {
		out := make([]string, len(items))
		for i, b := range items {
			out[i] = fmt.Sprintf("%s@%d", b.Name, b.Position)
		}
		return strings.Join(out, ", ")
	}
	recipesOf := func(c *client, query string) string {
		t.Helper()
		var out struct{ Items []struct{ Name string } }
		c.want(200, "GET", "/api/v1/recipes?"+query, nil, &out)
		got := make([]string, len(out.Items))
		for i, r := range out.Items {
			got[i] = r.Name
		}
		sort.Strings(got)
		return strings.Join(got, ", ")
	}

	t.Run("sign-in is necessary", func(t *testing.T) {
		anon.want(401, "GET", books, nil, nil)
		anon.want(401, "POST", books, obj{"name": "Mine"}, nil)
		anon.want(401, "PUT", books+"/order", obj{"ids": []string{}}, nil)
	})

	var quickBook, sweetBook, joesBook cookbook

	t.Run("make cookbooks", func(t *testing.T) {
		if got := list(admin); len(got) != 0 {
			t.Fatalf("cookbooks at first: %+v", got)
		}
		quickBook = do(admin, 201, "POST", books, obj{"name": "  Quick dinners ", "description": " Fast. ", "filter": ` tags.id = "` + quick + `" `})
		if quickBook.Name != "Quick dinners" || quickBook.Slug != "quick-dinners" || quickBook.Description != "Fast." ||
			quickBook.Filter != `tags.id = "`+quick+`"` || quickBook.Position != 0 || !quickBook.CanEdit || quickBook.Public ||
			quickBook.Household.ID != adminMe.Household.ID || quickBook.Household.Name != adminMe.Household.Name {
			t.Errorf("new cookbook: %+v", quickBook)
		}
		sweetBook = do(ann, 201, "POST", books, obj{"name": "Sweet", "filter": `tags.slug = "sweet"`, "public": true})
		if sweetBook.Position != 1 || !sweetBook.Public {
			t.Errorf("second cookbook: %+v", sweetBook)
		}
		// The slug is unique in the group, so the same name in another household gets a number.
		joesBook = do(joe, 201, "POST", books, obj{"name": "Sweet"})
		if joesBook.Slug != "sweet-1" || joesBook.Position != 0 || joesBook.Filter != "" {
			t.Errorf("cookbook of the other household: %+v", joesBook)
		}
		// Another group has its own slugs.
		if b := do(eve, 201, "POST", books, obj{"name": "Sweet"}); b.Slug != "sweet" {
			t.Errorf("cookbook of another group: %+v", b)
		}

		for name, body := range map[string]obj{
			"no name":                        {"description": "x"},
			"an empty name":                  {"name": ""},
			"a name of spaces":               {"name": "   "},
			"a name that is too long":        {"name": strings.Repeat("a", 257)},
			"a filter with an unknown field": {"name": "Bad", "filter": "color = 3"},
			"a filter that is cut off":       {"name": "Bad", "filter": "name ="},
			"a filter that is too long":      {"name": "Bad", "filter": `name = "` + strings.Repeat("a", 2000) + `"`},
		} {
			if status := admin.call("POST", books, body, nil); status != 422 {
				t.Errorf("%s: status %d, want 422", name, status)
			}
		}
	})

	t.Run("the group reads, the household changes", func(t *testing.T) {
		// The own cookbooks are first. The others have the name of their household.
		if got := names(list(admin)); got != "Quick dinners@0, Sweet@1, Sweet@0" {
			t.Errorf("cookbooks for ben: %s", got)
		}
		mine := list(joe)
		if got := names(mine); got != "Sweet@0, Quick dinners@0, Sweet@1" {
			t.Errorf("cookbooks for joe: %s", got)
		}
		if !mine[0].CanEdit || mine[1].CanEdit || mine[1].Household.Name != adminMe.Household.Name || mine[0].Household.Name != "Neighbors" {
			t.Errorf("cookbooks for joe: %+v", mine)
		}
		if got := list(eve); len(got) != 1 {
			t.Errorf("cookbooks of the other group: %+v", got)
		}

		if b := do(joe, 200, "GET", books+"/"+quickBook.ID, nil); b.Name != "Quick dinners" || b.CanEdit {
			t.Errorf("a cookbook of another household: %+v", b)
		}
		if b := do(joe, 200, "GET", books+"/slug/quick-dinners", nil); b.ID != quickBook.ID {
			t.Errorf("by slug: %+v", b)
		}
		eve.want(404, "GET", books+"/"+quickBook.ID, nil, nil)
		eve.want(404, "GET", books+"/slug/quick-dinners", nil, nil)
		admin.want(404, "GET", books+"/slug/no-such-book", nil, nil)

		body := obj{"name": "Taken"}
		joe.want(404, "PUT", books+"/"+quickBook.ID, body, nil)
		joe.want(404, "DELETE", books+"/"+quickBook.ID, nil, nil)
		eve.want(404, "PUT", books+"/"+quickBook.ID, body, nil)
		eve.want(404, "DELETE", books+"/"+quickBook.ID, nil, nil)
		joe.want(404, "PUT", books+"/order", obj{"ids": []string{quickBook.ID}}, nil)
		if b := do(admin, 200, "GET", books+"/"+quickBook.ID, nil); b.Name != "Quick dinners" {
			t.Errorf("after the tries of other households: %+v", b)
		}
	})

	t.Run("the recipes of a cookbook", func(t *testing.T) {
		if got := recipesOf(admin, "cookbook="+quickBook.ID); got != "Lemon cake, Tomato soup" {
			t.Errorf("quick, by id: %s", got)
		}
		// The slug works too, and so does a cookbook of another household.
		if got := recipesOf(joe, "cookbook=quick-dinners"); got != "Lemon cake, Tomato soup" {
			t.Errorf("quick, by slug, for joe: %s", got)
		}
		// The recipes are those of the group, not only of the household of the cookbook.
		if got := recipesOf(admin, "cookbook=sweet"); got != "Joe's pie, Lemon cake" {
			t.Errorf("sweet: %s", got)
		}
		// A cookbook without a filter has all recipes of the group.
		if got := recipesOf(admin, "cookbook=sweet-1"); got != "Bean stew, Joe's pie, Lemon cake, Tomato soup" {
			t.Errorf("no filter: %s", got)
		}
		// Search text and a filter of the request make the list smaller.
		if got := recipesOf(admin, "cookbook=quick-dinners&q=soup"); got != "Tomato soup" {
			t.Errorf("with search text: %s", got)
		}
		if got := recipesOf(admin, "cookbook=quick-dinners&filter="+`tags.slug%20%3D%20%22sweet%22`); got != "Lemon cake" {
			t.Errorf("with a filter: %s", got)
		}
		if got := recipesOf(admin, "cookbook=sweet-1&filter="+`name%20%3D%20%22Bean%20stew%22%20OR%20name%20%3D%20%22Joe%27s%20pie%22`); got != "Bean stew, Joe's pie" {
			t.Errorf("no filter in the cookbook, OR in the request: %s", got)
		}
		admin.want(404, "GET", "/api/v1/recipes?cookbook=no-such-book", nil, nil)
		admin.want(404, "GET", "/api/v1/recipes?cookbook="+adminMe.ID, nil, nil)
		// The slug "sweet" of the other group is another cookbook, and its id is not of this group.
		var theirs struct{ Items []cookbook }
		eve.want(200, "GET", books, nil, &theirs)
		admin.want(404, "GET", "/api/v1/recipes?cookbook="+theirs.Items[0].ID, nil, nil)
		if got := recipesOf(eve, "cookbook=sweet"); got != "Eve's salad" {
			t.Errorf("the cookbook of the other group: %s", got)
		}
	})

	t.Run("change a cookbook", func(t *testing.T) {
		// A new name gives a new slug. Fields that the body does not have become empty.
		b := do(ann, 200, "PUT", books+"/"+quickBook.ID, obj{"name": "Fast food"})
		if b.Slug != "fast-food" || b.Description != "" || b.Filter != "" || b.Position != 0 {
			t.Errorf("after a new name: %+v", b)
		}
		admin.want(404, "GET", books+"/slug/quick-dinners", nil, nil)
		// The same slug stays for a name that differs only in capital letters.
		if b = do(admin, 200, "PUT", books+"/"+quickBook.ID, obj{"name": "FAST food", "filter": `tags.id = "` + quick + `"`}); b.Slug != "fast-food" || b.Name != "FAST food" {
			t.Errorf("after capital letters: %+v", b)
		}
		// A name that another cookbook of the group has gets a number, and keeps it.
		if b = do(admin, 200, "PUT", books+"/"+quickBook.ID, obj{"name": "Sweet"}); b.Slug != "sweet-2" {
			t.Errorf("a name that is taken: %+v", b)
		}
		if b = do(admin, 200, "PUT", books+"/"+quickBook.ID, obj{"name": "sweet", "description": "More"}); b.Slug != "sweet-2" {
			t.Errorf("the slug with a number after a change: %+v", b)
		}
		quickBook = do(admin, 200, "PUT", books+"/"+quickBook.ID, obj{"name": "Quick dinners", "filter": `tags.id = "` + quick + `"`})
		if quickBook.Slug != "quick-dinners" {
			t.Errorf("back to the first name: %+v", quickBook)
		}
		admin.want(422, "PUT", books+"/"+quickBook.ID, obj{"name": "Quick dinners", "filter": "nothing"}, nil)
		admin.want(422, "PUT", books+"/"+quickBook.ID, obj{"name": " "}, nil)
		admin.want(404, "PUT", books+"/"+adminMe.ID, obj{"name": "No book"}, nil)
	})

	t.Run("order", func(t *testing.T) {
		third := do(admin, 201, "POST", books, obj{"name": "Third"})
		var out struct{ Items []cookbook }
		admin.want(200, "PUT", books+"/order", obj{"ids": []string{third.ID, quickBook.ID, sweetBook.ID}}, &out)
		if got := names(out.Items); got != "Third@0, Quick dinners@1, Sweet@2, Sweet@0" {
			t.Errorf("after the new order: %s", got)
		}
		// The cookbooks that the order does not name stay after it.
		ann.want(200, "PUT", books+"/order", obj{"ids": []string{sweetBook.ID}}, nil)
		if got := names(list(admin)); got != "Sweet@0, Third@1, Quick dinners@2, Sweet@0" {
			t.Errorf("after a part of an order: %s", got)
		}
		admin.want(422, "PUT", books+"/order", obj{"ids": []string{third.ID, third.ID}}, nil)
		admin.want(404, "PUT", books+"/order", obj{"ids": []string{third.ID, joesBook.ID}}, nil)
		if got := names(list(admin)); got != "Sweet@0, Third@1, Quick dinners@2, Sweet@0" {
			t.Errorf("after orders that are not valid: %s", got)
		}
		admin.want(204, "DELETE", books+"/"+third.ID, nil, nil)
	})

	t.Run("delete", func(t *testing.T) {
		before := recipesOf(admin, "")
		admin.want(204, "DELETE", books+"/"+sweetBook.ID, nil, nil)
		admin.want(404, "DELETE", books+"/"+sweetBook.ID, nil, nil)
		admin.want(404, "GET", books+"/"+sweetBook.ID, nil, nil)
		if got := recipesOf(admin, ""); got != before {
			t.Errorf("recipes after the cookbook is gone: %s, want %s", got, before)
		}
		// A new cookbook goes after the last one, also after a gap.
		if b := do(admin, 201, "POST", books, obj{"name": "Later"}); b.Position != 3 {
			t.Errorf("position after a delete: %+v", b)
		}
	})

	t.Run("two people at the same time", func(t *testing.T) {
		var wg sync.WaitGroup
		statuses := make([]int, 12)
		for i := range statuses {
			wg.Add(1)
			go func() {
				defer wg.Done()
				c := admin
				if i%2 == 1 {
					c = ann
				}
				statuses[i] = c.call("POST", books, obj{"name": "Party"}, nil)
			}()
		}
		wg.Wait()
		for i, s := range statuses {
			if s != 201 {
				t.Errorf("request %d: status %d", i, s)
			}
		}
		var slugs []string
		var positions []int
		for _, b := range list(admin) {
			if b.Name == "Party" {
				slugs = append(slugs, b.Slug)
				positions = append(positions, b.Position)
			}
		}
		sort.Strings(slugs)
		want := []string{"party", "party-1", "party-10", "party-11", "party-2", "party-3", "party-4", "party-5", "party-6", "party-7", "party-8", "party-9"}
		if !slices.Equal(slugs, want) {
			t.Errorf("slugs: %v", slugs)
		}
		sorted := slices.Clone(positions)
		sort.Ints(sorted)
		if len(slices.Compact(sorted)) != 12 {
			t.Errorf("two cookbooks have the same position: %v", positions)
		}
	})

	t.Run("limits", func(t *testing.T) {
		have := 0
		for _, b := range list(admin) {
			if b.CanEdit {
				have++
			}
		}
		for i := have; i < 100; i++ {
			admin.want(201, "POST", books, obj{"name": fmt.Sprintf("Book %d", i)}, nil)
		}
		admin.want(409, "POST", books, obj{"name": "One too many"}, nil)
		// The limit is for each household.
		joe.want(201, "POST", books, obj{"name": "Room here"}, nil)
	})

	t.Run("a deleted group takes its cookbooks with it", func(t *testing.T) {
		ctx := context.Background()
		var n int
		if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM cookbooks`).Scan(&n); err != nil || n != 103 {
			t.Fatalf("cookbooks: %d, %v", n, err)
		}
		if _, err := e.pool.Exec(ctx, `DELETE FROM groups WHERE id = $1`, adminMe.Group.ID); err != nil {
			t.Fatal(err)
		}
		if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM cookbooks`).Scan(&n); err != nil || n != 1 {
			t.Errorf("cookbooks after the group is gone: %d, %v", n, err)
		}
	})
}
