package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

type bulkRecipe struct {
	ID, Name, Slug string
	Settings       struct{ Public, ShowNutrition, Locked bool }
	Tags           []struct{ ID string }
	Categories     []struct{ ID string }
	UpdatedAt      time.Time
}

// send makes a request with a JSON body and returns the status and the body.
func (c *client) send(method, path string, body any) (int, string) {
	c.t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, c.base+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(data)
}

// TestRecipeBulk checks the changes to many recipes at once.
func TestRecipeBulk(t *testing.T) {
	e := newEnv(t, true)
	ben, _ := e.setup(t, "ben") // admin, household Smiths
	ann, _ := e.join(t, ben, "ann")
	var other struct{ ID string }
	ben.want(201, "POST", "/api/v1/groups/self/households", obj{"name": "Neighbors"}, &other)
	joe := e.otherHousehold(t, ben, other.ID, "joe")
	eve := newClient(t, e.url) // another group
	eve.want(201, "POST", "/api/v1/auth/register", account("eve"), nil)
	anon := newClient(t, e.url)

	create := func(c *client, path string, body obj) string {
		t.Helper()
		var out struct{ ID string }
		c.want(201, "POST", path, body, &out)
		return out.ID
	}
	dinner := create(ben, "/api/v1/tags", obj{"name": "Dinner"})
	quick := create(ben, "/api/v1/tags", obj{"name": "Quick"})
	soups := create(ben, "/api/v1/categories", obj{"name": "Soups"})
	evesTag := create(eve, "/api/v1/tags", obj{"name": "Mine"})
	recipe := func(c *client, name string, extra obj) bulkRecipe {
		t.Helper()
		body := obj{"name": name}
		for k, v := range extra {
			body[k] = v
		}
		var r bulkRecipe
		c.want(201, "POST", "/api/v1/recipes", body, &r)
		return r
	}
	get := func(id string) bulkRecipe {
		t.Helper()
		var r bulkRecipe
		ben.want(200, "GET", "/api/v1/recipes/"+id, nil, &r)
		return r
	}
	tagIDs := func(r bulkRecipe) []string {
		ids := []string{}
		for _, x := range r.Tags {
			ids = append(ids, x.ID)
		}
		slices.Sort(ids)
		return ids
	}
	sorted := func(ids ...string) []string { slices.Sort(ids); return ids }

	stew := recipe(ann, "Stew", obj{"tagIds": []string{quick}})
	soup := recipe(ann, "Soup", nil)
	pie := recipe(ben, "Pie", obj{"settings": obj{"public": true, "showNutrition": true, "showAssets": true, "landscapeView": false, "disableComments": false, "locked": true}})
	bread := recipe(ben, "Bread", nil)
	const update, remove = "/api/v1/recipes/bulk/update", "/api/v1/recipes/bulk/delete"

	t.Run("add tags and categories, and set settings", func(t *testing.T) {
		before := get(stew.ID).UpdatedAt
		var out struct{ Count int }
		// An id two times counts one time.
		ann.want(200, "POST", update, obj{
			"recipeIds": []string{stew.ID, soup.ID, stew.ID}, "tagIds": []string{dinner},
			"categoryIds": []string{soups}, "settings": obj{"public": false},
		}, &out)
		if out.Count != 2 {
			t.Errorf("count: %d", out.Count)
		}
		s := get(stew.ID)
		// Stew keeps Quick. The settings that the body does not name stay.
		if got := tagIDs(s); !slices.Equal(got, sorted(dinner, quick)) || len(s.Categories) != 1 || s.Categories[0].ID != soups {
			t.Errorf("stew: %+v", s)
		}
		if s.Settings.Public || s.Settings.ShowNutrition != stew.Settings.ShowNutrition || !s.UpdatedAt.After(before) {
			t.Errorf("stew settings: %+v, before %+v", s, stew)
		}
		if got := get(soup.ID); got.Settings.Public || len(got.Tags) != 1 {
			t.Errorf("soup: %+v", got)
		}
		// Only settings: the tags stay.
		ann.want(200, "POST", update, obj{"recipeIds": []string{stew.ID}, "settings": obj{"public": true, "disableComments": true}}, &out)
		if s := get(stew.ID); !s.Settings.Public || len(s.Tags) != 2 {
			t.Errorf("stew after settings: %+v", s)
		}
	})

	t.Run("all or nothing", func(t *testing.T) {
		// The pie is locked and Ann is not its owner: nothing changes,
		// and the answer names the pie.
		status, body := ann.send("POST", update, obj{"recipeIds": []string{soup.ID, pie.ID}, "tagIds": []string{quick}})
		if status != 403 || !strings.Contains(body, "Pie") || strings.Contains(body, "Soup") {
			t.Errorf("locked pie: %d %s", status, body)
		}
		if got := get(soup.ID); len(got.Tags) != 1 {
			t.Errorf("the soup changed: %+v", got)
		}
		// Only the owner and admins lock and unlock.
		ann.want(403, "POST", update, obj{"recipeIds": []string{bread.ID}, "settings": obj{"locked": true}}, nil)
		ann.want(200, "POST", update, obj{"recipeIds": []string{soup.ID}, "settings": obj{"locked": true}}, nil)
		ben.want(200, "POST", update, obj{"recipeIds": []string{soup.ID, pie.ID}, "settings": obj{"locked": false}}, nil)
		// Another household edits the recipes only when the household of
		// the recipes allows it.
		status, body = joe.send("POST", update, obj{"recipeIds": []string{bread.ID, pie.ID}, "tagIds": []string{dinner}})
		if status != 403 || !strings.Contains(body, "Bread, Pie") {
			t.Errorf("another household: %d %s", status, body)
		}
		var me struct{ Household struct{ Name string } }
		ben.want(200, "GET", "/api/v1/me", nil, &me)
		ben.want(200, "PUT", "/api/v1/households/self", obj{"name": me.Household.Name, "private": true, "lockRecipeEdits": false, "firstDayOfWeek": 0}, nil)
		joe.want(200, "POST", update, obj{"recipeIds": []string{bread.ID, pie.ID}, "tagIds": []string{dinner}}, nil)
	})

	t.Run("refused requests", func(t *testing.T) {
		ann.want(422, "POST", update, obj{"recipeIds": []string{stew.ID}}, nil)
		ann.want(422, "POST", update, obj{"recipeIds": []string{}, "tagIds": []string{dinner}}, nil)
		ann.want(422, "POST", update, obj{"recipeIds": []string{stew.ID}, "tagIds": []string{evesTag}}, nil)
		ann.want(404, "POST", update, obj{"recipeIds": []string{stew.ID, "01a27811-a937-7038-8bcd-6d8d3fa60f46"}, "tagIds": []string{dinner}}, nil)
		eve.want(404, "POST", update, obj{"recipeIds": []string{stew.ID}, "tagIds": []string{evesTag}}, nil)
		eve.want(404, "POST", remove, obj{"recipeIds": []string{stew.ID}}, nil)
		anon.want(401, "POST", update, obj{"recipeIds": []string{stew.ID}, "tagIds": []string{dinner}}, nil)
		anon.want(401, "POST", remove, obj{"recipeIds": []string{stew.ID}}, nil)
		many := make([]string, 501)
		for i := range many {
			many[i] = stew.ID
		}
		ann.want(422, "POST", update, obj{"recipeIds": many, "tagIds": []string{dinner}}, nil)
	})

	t.Run("export", func(t *testing.T) {
		q := url.Values{"ids": {stew.ID, pie.ID, stew.ID}}
		res, data := joe.fetch("/api/v1/recipes/bulk/export?"+q.Encode(), nil)
		if res.StatusCode != 200 || res.Header.Get("Content-Type") != "application/zip" || !strings.Contains(res.Header.Get("Content-Disposition"), "recipes-") {
			t.Fatalf("export: %d %v", res.StatusCode, res.Header)
		}
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		names := []string{}
		for _, f := range zr.File {
			names = append(names, f.Name)
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			inner, _ := io.ReadAll(rc)
			rc.Close()
			ir, err := zip.NewReader(bytes.NewReader(inner), int64(len(inner)))
			if err != nil {
				t.Fatalf("%s is not a zip: %v", f.Name, err)
			}
			if _, err := ir.Open("recipe.json"); err != nil {
				t.Errorf("%s has no recipe.json", f.Name)
			}
		}
		if strings.Join(names, ",") != "stew.zip,pie.zip" {
			t.Errorf("files: %v", names)
		}
		if res, _ := joe.fetch("/api/v1/recipes/bulk/export?ids=01a27811-a937-7038-8bcd-6d8d3fa60f46&ids="+stew.ID, nil); res.StatusCode != 404 {
			t.Errorf("unknown id: %d", res.StatusCode)
		}
		if res, _ := eve.fetch("/api/v1/recipes/bulk/export?ids="+stew.ID, nil); res.StatusCode != 404 {
			t.Errorf("another group: %d", res.StatusCode)
		}
		if res, _ := anon.fetch("/api/v1/recipes/bulk/export?ids="+stew.ID, nil); res.StatusCode != 401 {
			t.Errorf("no sign-in: %d", res.StatusCode)
		}
		if res, _ := joe.fetch("/api/v1/recipes/bulk/export", nil); res.StatusCode != 422 {
			t.Errorf("no ids: %d", res.StatusCode)
		}
		many := url.Values{}
		for range 101 {
			many.Add("ids", stew.ID)
		}
		if res, _ := joe.fetch("/api/v1/recipes/bulk/export?"+many.Encode(), nil); res.StatusCode != 422 {
			t.Errorf("101 ids: %d", res.StatusCode)
		}
	})

	t.Run("delete", func(t *testing.T) {
		// Ann owns the stew, not the bread: nothing goes.
		status, body := ann.send("POST", remove, obj{"recipeIds": []string{stew.ID, bread.ID}})
		if status != 403 || !strings.Contains(body, "Bread") {
			t.Errorf("delete the bread of Ben: %d %s", status, body)
		}
		ben.want(200, "GET", "/api/v1/recipes/"+stew.ID, nil, nil)
		var out struct{ Count int }
		ann.want(200, "POST", remove, obj{"recipeIds": []string{stew.ID, soup.ID}}, &out)
		if out.Count != 2 {
			t.Errorf("count: %d", out.Count)
		}
		ben.want(404, "GET", "/api/v1/recipes/"+stew.ID, nil, nil)
		ben.want(404, "GET", "/api/v1/recipes/"+soup.ID, nil, nil)
		// An admin deletes any recipe of the group.
		ben.want(200, "POST", remove, obj{"recipeIds": []string{bread.ID, pie.ID}}, &out)
		ben.want(404, "POST", remove, obj{"recipeIds": []string{bread.ID}}, nil)
	})
}
