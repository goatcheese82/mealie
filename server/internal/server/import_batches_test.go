package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type importItem struct {
	ID         string
	Kind       string
	URL        string
	Files      []string
	Status     string
	Recipe     *struct{ ID, Name, Slug string }
	Warnings   []string
	Error      string
	HTTPStatus int
}

type importBatch struct {
	ID                           string
	Total, Done, Failed          int
	Finished                     bool
	ImportTags, ImportCategories bool
	UseAI                        bool
	Items                        []importItem
}

// show gives the items as "status error httpStatus recipe [warnings]".
func (b importBatch) show() []string {
	out := []string{}
	for _, i := range b.Items {
		name := ""
		if i.Recipe != nil {
			name = i.Recipe.Name
		}
		out = append(out, strings.TrimSpace(fmt.Sprintf("%s %s %d %s %v", i.Status, i.Error, i.HTTPStatus, name, i.Warnings)))
	}
	return out
}

// events reads a stream of server-sent events to its end.
func events(t *testing.T, c *client, path string) (names []string, last importBatch) {
	t.Helper()
	res, body := c.fetch(path, nil)
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("events: status %d, type %q, body %s", res.StatusCode, res.Header.Get("Content-Type"), body)
	}
	for _, block := range strings.Split(strings.TrimSpace(string(body)), "\n\n") {
		var name, data string
		for _, line := range strings.Split(block, "\n") {
			if v, ok := strings.CutPrefix(line, "event: "); ok {
				name = v
			}
			if v, ok := strings.CutPrefix(line, "data: "); ok {
				data = v
			}
		}
		if name == "" {
			continue // a comment
		}
		names = append(names, name)
		if name == "progress" {
			last = importBatch{}
			if err := json.Unmarshal([]byte(data), &last); err != nil {
				t.Fatalf("event data %q: %v", data, err)
			}
		}
	}
	return names, last
}

func TestRecipeImportBatches(t *testing.T) {
	e := newEnv(t, true)
	admin, _ := e.setup(t, "ben")
	ann, _ := e.join(t, admin, "ann") // the same household
	eve := newClient(t, e.url)        // another group
	eve.want(201, "POST", "/api/v1/auth/register", account("eve"), nil)
	var other struct{ ID string }
	admin.want(201, "POST", "/api/v1/groups/self/households", obj{"name": "Neighbors"}, &other)
	joe := e.otherHousehold(t, admin, other.ID, "joe") // the same group, another household
	web, hits := site(t)

	// A page that does not answer until the test opens the gate.
	gate := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-gate:
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, importPage, "")
	}))
	t.Cleanup(slow.Close)
	t.Cleanup(func() {
		select {
		case <-gate:
		default:
			close(gate)
		}
	})

	const base = "/api/v1/recipes/import/batches"
	wait := func(c *client, id string) importBatch {
		t.Helper()
		var b importBatch
		for deadline := time.Now().Add(60 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
			c.want(200, "GET", base+"/"+id, nil, &b)
			if b.Finished {
				return b
			}
		}
		t.Fatalf("the batch did not finish: %v", b.show())
		return b
	}
	same := func(t *testing.T, got, want []string) {
		t.Helper()
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}

	var first importBatch
	t.Run("imports each address", func(t *testing.T) {
		admin.want(202, "POST", base, obj{"importTags": true, "urls": []string{
			"Soup - " + web.URL + "/soup",
			"",
			"not an address",
			web.URL + "/forbidden",
			web.URL + "/soup", // two times in the list
			"http://10.0.0.1/recipe",
			web.URL + "/title-only",
			web.URL + "/empty",
			"   ",
			web.URL + "/no-image",
		}}, &first)
		if first.Total != 7 || first.Failed != 1 || first.Done != 0 || first.Finished || !first.ImportTags || first.ImportCategories {
			t.Fatalf("new batch: %+v", first)
		}
		if i := first.Items[1]; i.URL != "not an address" || i.Status != "failed" || i.Error != "bad_url" {
			t.Errorf("the line without an address: %+v", i)
		}
		if i := first.Items[0]; i.URL != web.URL+"/soup" || (i.Status != "pending" && i.Status != "running") {
			t.Errorf("the first address: %+v", i)
		}
		done := wait(admin, first.ID)
		same(t, done.show(), []string{
			"done  0 Tomato Soup []",
			"failed bad_url 0  []",
			"failed fetch_failed 403  []",
			"failed blocked 0  []",
			"done  0 A nice page [no_recipe_data]",
			"failed no_recipe 0  []",
			"done  0 Tomato Soup []",
		})
		if done.Total != 7 || done.Done != 3 || done.Failed != 4 {
			t.Errorf("counts: %+v", done)
		}
		if done.Items[0].Recipe.Slug != "tomato-soup" || done.Items[6].Recipe.Slug != "tomato-soup-1" {
			t.Errorf("slugs: %+v %+v", done.Items[0].Recipe, done.Items[6].Recipe)
		}
		// The recipes are the admin's, with the tags of the page.
		var r recipe
		admin.want(200, "GET", "/api/v1/recipes/"+done.Items[0].Recipe.ID, nil, &r)
		if r.SourceURL != web.URL+"/soup" || len(r.Tags) != 2 || len(r.Categories) != 0 || !r.CanDelete {
			t.Errorf("recipe: source %q, tags %v, categories %v", r.SourceURL, r.Tags, r.Categories)
		}
		if n := hits.Load(); n != 2 {
			t.Errorf("the site got %d requests for recipe pages, want 2", n)
		}
	})

	t.Run("events of a finished batch", func(t *testing.T) {
		names, last := events(t, admin, base+"/"+first.ID+"/events")
		if len(names) != 1 || names[0] != "progress" || !last.Finished || last.Done != 3 || len(last.Items) != 7 {
			t.Errorf("events %v, last %+v", names, last)
		}
	})

	t.Run("events until the batch is finished", func(t *testing.T) {
		var b importBatch
		admin.want(202, "POST", base, obj{"urls": []string{slow.URL + "/a", web.URL + "/soup", slow.URL + "/b"}}, &b)
		type result struct {
			names []string
			last  importBatch
		}
		got := make(chan result, 1)
		go func() {
			names, last := events(t, ann, base+"/"+b.ID+"/events")
			got <- result{names, last}
		}()
		// The stream is open while the two slow pages wait.
		select {
		case r := <-got:
			t.Fatalf("the stream ended before the batch: %v %+v", r.names, r.last)
		case <-time.After(700 * time.Millisecond):
		}
		close(gate)
		select {
		case r := <-got:
			if len(r.names) < 2 || !r.last.Finished || r.last.Done != 3 {
				t.Errorf("events %v, last %+v", r.names, r.last.show())
			}
			for _, name := range r.names {
				if name != "progress" {
					t.Errorf("event %q", name)
				}
			}
		case <-time.After(60 * time.Second):
			t.Fatal("the stream did not end")
		}
	})

	t.Run("the household sees the batch and other people do not", func(t *testing.T) {
		var list struct{ Items []importBatch }
		ann.want(200, "GET", base, nil, &list)
		if len(list.Items) != 2 || list.Items[1].ID != first.ID || list.Items[1].Done != 3 || list.Items[1].Failed != 4 ||
			list.Items[1].Total != 7 || !list.Items[1].Finished || !list.Items[0].Finished {
			t.Errorf("list: %+v", list.Items)
		}
		ann.want(200, "GET", base+"/"+first.ID, nil, nil)
		for _, c := range []*client{joe, eve} {
			c.want(200, "GET", base, nil, &list)
			if len(list.Items) != 0 {
				t.Errorf("another household sees %d batches", len(list.Items))
			}
			c.want(404, "GET", base+"/"+first.ID, nil, nil)
			c.want(404, "GET", base+"/"+first.ID+"/events", nil, nil)
			c.want(404, "DELETE", base+"/"+first.ID, nil, nil)
		}
		newClient(t, e.url).want(401, "GET", base+"/"+first.ID+"/events", nil, nil)
		newClient(t, e.url).want(401, "POST", base, obj{"urls": []string{web.URL + "/soup"}}, nil)
	})

	t.Run("a member owns the recipes of their batch", func(t *testing.T) {
		var b importBatch
		ann.want(202, "POST", base, obj{"importTags": true, "urls": []string{web.URL + "/latin1"}}, &b)
		done := wait(ann, b.ID)
		same(t, done.show(), []string{"done  0 Crème []"})
		var r recipe
		ann.want(200, "GET", "/api/v1/recipes/"+done.Items[0].Recipe.ID, nil, &r)
		if !r.CanEdit || !r.CanDelete {
			t.Errorf("ann cannot change her recipe: %+v", r)
		}
	})

	t.Run("delete", func(t *testing.T) {
		ann.want(204, "DELETE", base+"/"+first.ID, nil, nil)
		admin.want(404, "GET", base+"/"+first.ID, nil, nil)
		admin.want(404, "DELETE", base+"/"+first.ID, nil, nil)
		// The recipes stay.
		var list struct{ Items []recipe }
		admin.want(200, "GET", "/api/v1/recipes?q=tomato", nil, &list)
		if len(list.Items) < 2 {
			t.Errorf("%d recipes after the delete", len(list.Items))
		}
	})

	t.Run("limits", func(t *testing.T) {
		urls := func(n int) []string {
			out := make([]string, n)
			for i := range out {
				out[i] = fmt.Sprintf("http://10.0.0.1/%d", i)
			}
			return out
		}
		admin.want(422, "POST", base, obj{"urls": urls(201)}, nil)
		admin.want(422, "POST", base, obj{"urls": []string{"", "  "}}, nil)
		admin.want(422, "POST", base, obj{"urls": []string{}}, nil)
		admin.want(422, "POST", base, obj{"urls": urls(1001)}, nil)
		admin.want(422, "POST", base, obj{"urls": []string{"http://x.test/" + strings.Repeat("a", 4100)}}, nil)
		var b importBatch
		admin.want(202, "POST", base, obj{"urls": urls(200)}, &b)
		if done := wait(admin, b.ID); done.Failed != 200 || done.Items[199].Error != "blocked" {
			t.Errorf("200 blocked addresses: %d failed", done.Failed)
		}
	})
}
