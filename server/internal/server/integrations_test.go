package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// receiver is a program that gets the data of actions and webhooks.
type receiver struct {
	*httptest.Server
	mu   sync.Mutex
	hits []hit
}

type hit struct {
	Path string
	Body map[string]any
}

// newReceiver answers 204 at every path but these: /fail gives 500, /gone
// gives 404, and /flaky gives 500 for the first request and 204 after it.
func newReceiver(t *testing.T) *receiver {
	t.Helper()
	r := &receiver{}
	r.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		data, _ := io.ReadAll(req.Body)
		var body map[string]any
		if req.Method != http.MethodPost || !strings.HasPrefix(req.Header.Get("Content-Type"), "application/json") || json.Unmarshal(data, &body) != nil {
			http.Error(w, "want a POST with JSON", http.StatusBadRequest)
			return
		}
		r.mu.Lock()
		r.hits = append(r.hits, hit{Path: req.URL.Path, Body: body})
		n := 0
		for _, h := range r.hits {
			if h.Path == req.URL.Path {
				n++
			}
		}
		r.mu.Unlock()
		switch {
		case req.URL.Path == "/fail", req.URL.Path == "/flaky" && n == 1:
			http.Error(w, "no", http.StatusInternalServerError)
		case req.URL.Path == "/gone":
			http.NotFound(w, req)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	t.Cleanup(r.Close)
	return r
}

// at returns the requests that came to a path.
func (r *receiver) at(path string) []map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []map[string]any
	for _, h := range r.hits {
		if h.Path == path {
			out = append(out, h.Body)
		}
	}
	return out
}

// wait waits until n requests came to a path, and returns them.
func (r *receiver) wait(t *testing.T, path string, n int) []map[string]any {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		got := r.at(path)
		if len(got) >= n {
			return got
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s got %d requests, want %d", path, len(got), n)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

type sendResult struct {
	OK      bool
	Problem string
	Status  int
}

func TestRecipeActions(t *testing.T) {
	e := newEnv(t, true)
	ben, _ := e.setup(t, "ben") // admin
	ann, _ := e.join(t, ben, "ann")
	var other struct{ ID string }
	ben.want(201, "POST", "/api/v1/groups/self/households", obj{"name": "Neighbors"}, &other)
	joe := e.otherHousehold(t, ben, other.ID, "joe") // the same group, another household
	eve := newClient(t, e.url)                       // another group, and its admin
	eve.want(201, "POST", "/api/v1/auth/register", account("eve"), nil)
	anon := newClient(t, e.url)
	hook := newReceiver(t)
	const actions = "/api/v1/recipe-actions"

	type action struct{ ID, Kind, Title, URL string }
	type list struct {
		Items   []action
		CanEdit bool
	}
	titles := func(c *client) string {
		t.Helper()
		var l list
		c.want(200, "GET", actions, nil, &l)
		var out []string
		for _, a := range l.Items {
			out = append(out, a.Kind+":"+a.Title)
		}
		return fmt.Sprint(out, l.CanEdit)
	}
	var soup, theirs struct{ ID, Slug string }
	ben.want(201, "POST", "/api/v1/recipes", obj{"name": "Tomato soup", "servings": 4}, &soup)
	eve.want(201, "POST", "/api/v1/recipes", obj{"name": "Theirs"}, &theirs)

	var send, open, fail action
	t.Run("make, change and delete", func(t *testing.T) {
		// A person who cannot organize reads the actions and cannot change them.
		if got := titles(ann); got != "[] false" {
			t.Errorf("ann: %s", got)
		}
		ann.want(403, "POST", actions, obj{"kind": "link", "title": "Open", "url": "https://example.com"}, nil)
		anon.want(401, "GET", actions, nil, nil)
		anon.want(401, "POST", actions, obj{"kind": "link", "title": "Open", "url": "https://example.com"}, nil)

		ben.want(201, "POST", actions, obj{"kind": "post", "title": " Send to the display ", "url": hook.URL + "/display"}, &send)
		ben.want(201, "POST", actions, obj{"kind": "link", "title": "open in the shop", "url": "https://shop.example/add?u=${url}&n=${servings}&s=${share-link-expires-seconds-600}"}, &open)
		ben.want(201, "POST", actions, obj{"kind": "post", "title": "Broken", "url": hook.URL + "/fail"}, &fail)
		if send.Title != "Send to the display" || send.Kind != "post" || open.URL != "https://shop.example/add?u=${url}&n=${servings}&s=${share-link-expires-seconds-600}" {
			t.Errorf("actions: %+v %+v", send, open)
		}
		// An address that a browser would run, or that is no address.
		for _, bad := range []string{"javascript:alert(1)", "JavaScript:alert(1)//http://x", "data:text/html,x", "ftp://example.com/x", "example.com", "http://", "https://exa mple.com", "//example.com", " "} {
			ben.want(422, "POST", actions, obj{"kind": "link", "title": "Bad", "url": bad}, nil)
			ben.want(422, "PUT", actions+"/"+open.ID, obj{"kind": "link", "title": "Bad", "url": bad}, nil)
		}
		ben.want(422, "POST", actions, obj{"kind": "get", "title": "Bad", "url": "https://example.com"}, nil)
		ben.want(422, "POST", actions, obj{"kind": "link", "title": "  ", "url": "https://example.com"}, nil)
		ben.want(422, "POST", actions, obj{"kind": "link", "title": strings.Repeat("x", 101), "url": "https://example.com"}, nil)

		// The order is by title, and the case does not count.
		if got := titles(ben); got != "[post:Broken link:open in the shop post:Send to the display] true" {
			t.Errorf("ben: %s", got)
		}
		if got := titles(ann); got != "[post:Broken link:open in the shop post:Send to the display] false" {
			t.Errorf("ann: %s", got)
		}
		// The actions are of the household.
		if got := titles(joe); got != "[] false" {
			t.Errorf("joe: %s", got)
		}
		if got := titles(eve); got != "[] true" {
			t.Errorf("eve: %s", got)
		}
		eve.want(404, "PUT", actions+"/"+open.ID, obj{"kind": "link", "title": "Mine", "url": "https://example.com"}, nil)
		eve.want(404, "DELETE", actions+"/"+open.ID, nil, nil)
		ann.want(403, "PUT", actions+"/"+open.ID, obj{"kind": "link", "title": "Mine", "url": "https://example.com"}, nil)
		ann.want(403, "DELETE", actions+"/"+open.ID, nil, nil)

		var changed action
		ben.want(200, "PUT", actions+"/"+open.ID, obj{"kind": "link", "title": "Shop", "url": "https://shop.example/?r=${slug}"}, &changed)
		if changed.ID != open.ID || changed.Title != "Shop" || changed.URL != "https://shop.example/?r=${slug}" {
			t.Errorf("changed: %+v", changed)
		}
		open = changed
	})

	t.Run("send a recipe", func(t *testing.T) {
		run := func(c *client, actionID string, body obj) sendResult {
			t.Helper()
			var res sendResult
			c.want(200, "POST", actions+"/"+actionID+"/run", body, &res)
			return res
		}
		// Every person of the household can use an action.
		if res := run(ann, send.ID, obj{"recipeId": soup.ID, "scale": 2}); !res.OK || res.Problem != "" || res.Status != 0 {
			t.Fatalf("result: %+v", res)
		}
		got := hook.at("/display")
		if len(got) != 1 {
			t.Fatalf("requests: %v", got)
		}
		body := got[0]
		recipe, _ := body["recipe"].(map[string]any)
		act, _ := body["action"].(map[string]any)
		if body["event"] != "recipe.action" || body["scale"] != 2.0 || body["recipeUrl"] != testBaseURL+"/recipe/"+soup.Slug ||
			act["id"] != send.ID || act["title"] != "Send to the display" || recipe["name"] != "Tomato soup" || recipe["servings"] != 4.0 ||
			recipe["id"] != soup.ID {
			t.Errorf("data: %v", body)
		}
		if sent, err := time.Parse(time.RFC3339, fmt.Sprint(body["sentAt"])); err != nil || time.Since(sent) > time.Minute {
			t.Errorf("sentAt: %v", body["sentAt"])
		}
		// Without a scale it is 1.
		run(ben, send.ID, obj{"recipeId": soup.ID})
		if got := hook.at("/display"); len(got) != 2 || got[1]["scale"] != 1.0 {
			t.Errorf("requests: %v", got)
		}

		// The answer says what went wrong.
		if res := run(ben, fail.ID, obj{"recipeId": soup.ID}); res.OK || res.Problem != "status" || res.Status != 500 {
			t.Errorf("an address with an error: %+v", res)
		}
		point := func(url string) {
			t.Helper()
			ben.want(200, "PUT", actions+"/"+fail.ID, obj{"kind": "post", "title": "Broken", "url": url}, nil)
		}
		// The server does not follow a redirect with the recipe.
		point(hook.URL + "/gone")
		if res := run(ben, fail.ID, obj{"recipeId": soup.ID}); res.OK || res.Problem != "status" || res.Status != 404 {
			t.Errorf("an address that is gone: %+v", res)
		}
		// Addresses that the server must not call: a private address, the
		// metadata address of a cloud, and a host that the settings refuse.
		for _, url := range []string{"http://10.0.0.1/x", "http://169.254.169.254/latest/meta-data/", "http://[::1]:9/x", "http://denied.test/x"} {
			point(url)
			if res := run(ben, fail.ID, obj{"recipeId": soup.ID}); res.OK || res.Problem != "blocked" {
				t.Errorf("%s: %+v", url, res)
			}
		}
		// A port where nothing listens.
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		closed := "http://" + l.Addr().String() + "/x"
		l.Close()
		point(closed)
		if res := run(ben, fail.ID, obj{"recipeId": soup.ID}); res.OK || res.Problem != "unreachable" {
			t.Errorf("a closed port: %+v", res)
		}

		// The browser opens a link action. The server does not.
		ben.want(422, "POST", actions+"/"+open.ID+"/run", obj{"recipeId": soup.ID}, nil)
		// A recipe of another group, and an action of another household.
		ben.want(404, "POST", actions+"/"+send.ID+"/run", obj{"recipeId": theirs.ID}, nil)
		joe.want(404, "POST", actions+"/"+send.ID+"/run", obj{"recipeId": soup.ID}, nil)
		eve.want(404, "POST", actions+"/"+send.ID+"/run", obj{"recipeId": theirs.ID}, nil)
		anon.want(401, "POST", actions+"/"+send.ID+"/run", obj{"recipeId": soup.ID}, nil)
		ben.want(422, "POST", actions+"/"+send.ID+"/run", obj{"recipeId": soup.ID, "scale": -1}, nil)
		if got := hook.at("/display"); len(got) != 2 {
			t.Errorf("requests: %d", len(got))
		}
	})

	t.Run("the most actions and delete", func(t *testing.T) {
		for i := 3; i < 50; i++ {
			ben.want(201, "POST", actions, obj{"kind": "link", "title": fmt.Sprintf("More %02d", i), "url": "https://example.com"}, nil)
		}
		ben.want(409, "POST", actions, obj{"kind": "link", "title": "One more", "url": "https://example.com"}, nil)
		ben.want(204, "DELETE", actions+"/"+send.ID, nil, nil)
		ben.want(404, "DELETE", actions+"/"+send.ID, nil, nil)
		ben.want(404, "POST", actions+"/"+send.ID+"/run", obj{"recipeId": soup.ID}, nil)
		ben.want(201, "POST", actions, obj{"kind": "link", "title": "One more", "url": "https://example.com"}, nil)
	})
}

func TestWebhooks(t *testing.T) {
	e := newEnv(t, true)
	ctx := context.Background()
	ben, benMe := e.setup(t, "ben") // admin, household Smiths
	ann, annMe := e.join(t, ben, "ann")
	var other struct{ ID string }
	ben.want(201, "POST", "/api/v1/groups/self/households", obj{"name": "Neighbors"}, &other)
	joe := e.otherHousehold(t, ben, other.ID, "joe")
	if _, err := e.pool.Exec(ctx, "UPDATE users SET can_manage_household = true WHERE username = 'joe'"); err != nil {
		t.Fatal(err)
	}
	anon := newClient(t, e.url)
	hook := newReceiver(t)
	const hooks = "/api/v1/webhooks"

	type webhook struct {
		ID, Name, URL, Time string
		Enabled             bool
		LastSentAt          *time.Time
		LastProblem         string
		LastStatus          int
	}
	type list struct {
		Items    []webhook
		TimeZone string
	}
	// The days and the times of day are in the zone of the test server.
	today := time.Now().In(testZone)
	clock := func(day time.Time, hour, minute int) time.Time {
		return time.Date(day.Year(), day.Month(), day.Day(), hour, minute, 30, 0, testZone)
	}
	date := func(day time.Time) string { return day.Format(time.DateOnly) }
	tomorrow := today.AddDate(0, 0, 1)
	// fresh makes the server forget that it looked at the webhooks today.
	fresh := func() {
		t.Helper()
		if _, err := e.pool.Exec(ctx, "UPDATE webhooks SET last_run_on = NULL"); err != nil {
			t.Fatal(err)
		}
	}
	due := func(now time.Time) int {
		t.Helper()
		n, err := e.integrations.RunDue(ctx, now)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	one := func(c *client, id string) webhook {
		t.Helper()
		var l list
		c.want(200, "GET", hooks, nil, &l)
		for _, w := range l.Items {
			if w.ID == id {
				return w
			}
		}
		t.Fatalf("no webhook %s in %+v", id, l.Items)
		return webhook{}
	}
	// settled waits until the server wrote how a send ended.
	settled := func(c *client, id string) webhook {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for {
			if w := one(c, id); w.LastSentAt != nil {
				return w
			}
			if time.Now().After(deadline) {
				t.Fatalf("the webhook %s has no result", id)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}

	var soup struct{ ID, Slug string }
	ben.want(201, "POST", "/api/v1/recipes", obj{"name": "Tomato soup", "description": "Warm."}, &soup)
	ben.want(201, "POST", "/api/v1/meal-plan/entries", obj{"day": date(today), "entryType": "dinner", "recipeId": soup.ID, "recipeScale": 2, "note": "With bread"}, nil)
	ben.want(201, "POST", "/api/v1/meal-plan/entries", obj{"day": date(today), "entryType": "lunch", "title": "Leftovers"}, nil)
	ben.want(201, "POST", "/api/v1/meal-plan/entries", obj{"day": date(today), "wholeWeek": true, "entryType": "snack", "title": "Fruit"}, nil)
	ben.want(201, "POST", "/api/v1/meal-plan/entries", obj{"day": date(tomorrow), "entryType": "dinner", "title": "Pizza"}, nil)

	var morning, flaky, gone, off, theirs webhook
	t.Run("make and change", func(t *testing.T) {
		// Only a person who can manage the household.
		ann.want(403, "GET", hooks, nil, nil)
		ann.want(403, "POST", hooks, obj{"name": "Mine", "url": hook.URL, "enabled": true, "time": "07:30"}, nil)
		anon.want(401, "GET", hooks, nil, nil)

		ben.want(201, "POST", hooks, obj{"name": " Kitchen display ", "url": hook.URL + "/plan", "enabled": true, "time": "07:30"}, &morning)
		ben.want(201, "POST", hooks, obj{"name": "Flaky", "url": hook.URL + "/flaky", "enabled": true, "time": "18:00"}, &flaky)
		ben.want(201, "POST", hooks, obj{"name": "Gone", "url": hook.URL + "/gone", "enabled": true, "time": "18:00"}, &gone)
		ben.want(201, "POST", hooks, obj{"name": "Off", "url": hook.URL + "/off", "enabled": false, "time": "07:30"}, &off)
		joe.want(201, "POST", hooks, obj{"name": "Theirs", "url": hook.URL + "/theirs", "enabled": true, "time": "07:30"}, &theirs)
		if morning.Name != "Kitchen display" || morning.Time != "07:30" || !morning.Enabled || morning.LastSentAt != nil || morning.LastProblem != "" {
			t.Errorf("webhook: %+v", morning)
		}
		for _, bad := range []obj{
			{"name": "x", "url": hook.URL, "enabled": true, "time": "24:00"},
			{"name": "x", "url": hook.URL, "enabled": true, "time": "7:30"},
			{"name": "x", "url": hook.URL, "enabled": true, "time": "07:60"},
			{"name": "x", "url": hook.URL, "enabled": true, "time": "noon"},
			{"name": "x", "url": hook.URL, "enabled": true},
			{"name": " ", "url": hook.URL, "enabled": true, "time": "07:30"},
			{"name": "x", "url": "ftp://example.com", "enabled": true, "time": "07:30"},
			{"name": "x", "url": "javascript:alert(1)", "enabled": true, "time": "07:30"},
		} {
			ben.want(422, "POST", hooks, bad, nil)
		}

		var l list
		ben.want(200, "GET", hooks, nil, &l)
		var names []string
		for _, w := range l.Items {
			names = append(names, w.Time+" "+w.Name)
		}
		// By time of day, then by name.
		if fmt.Sprint(names) != "[07:30 Kitchen display 07:30 Off 18:00 Flaky 18:00 Gone]" || l.TimeZone != "test" {
			t.Errorf("list: %v in %s", names, l.TimeZone)
		}
		// The webhooks are of the household.
		var theirList list
		joe.want(200, "GET", hooks, nil, &theirList)
		if len(theirList.Items) != 1 || theirList.Items[0].ID != theirs.ID {
			t.Errorf("joe: %+v", theirList.Items)
		}
		joe.want(404, "PUT", hooks+"/"+morning.ID, obj{"name": "x", "url": hook.URL, "enabled": true, "time": "07:30"}, nil)
		joe.want(404, "DELETE", hooks+"/"+morning.ID, nil, nil)
		joe.want(404, "POST", hooks+"/"+morning.ID+"/test", nil, nil)

		// A person with the permission can read them.
		ben.want(200, "PUT", "/api/v1/households/self/members/"+annMe.ID+"/permissions", map[string]bool{"manageHousehold": true, "invite": false, "organize": false}, nil)
		ann.want(200, "GET", hooks, nil, &l)
		if len(l.Items) != 4 {
			t.Errorf("ann: %+v", l.Items)
		}

		var changed webhook
		ben.want(200, "PUT", hooks+"/"+off.ID, obj{"name": "Still off", "url": hook.URL + "/off2", "enabled": false, "time": "00:05"}, &changed)
		if changed.ID != off.ID || changed.Name != "Still off" || changed.URL != hook.URL+"/off2" || changed.Time != "00:05" || changed.Enabled {
			t.Errorf("changed: %+v", changed)
		}
	})

	t.Run("a saved webhook whose time has passed waits for tomorrow", func(t *testing.T) {
		// 00:00 has passed at every time of the day. 23:59 has not, but in
		// the last minute of the day.
		var early, late webhook
		ben.want(201, "POST", hooks, obj{"name": "Early", "url": hook.URL + "/early", "enabled": true, "time": "00:00"}, &early)
		ben.want(201, "POST", hooks, obj{"name": "Late", "url": hook.URL + "/late", "enabled": true, "time": "23:59"}, &late)
		now := time.Now().In(testZone)
		if now.Hour() == 23 && now.Minute() == 59 {
			t.Skip("the last minute of the day")
		}
		var ran, waits bool
		if err := e.pool.QueryRow(ctx, "SELECT last_run_on IS NOT NULL FROM webhooks WHERE id = $1", early.ID).Scan(&ran); err != nil {
			t.Fatal(err)
		}
		if err := e.pool.QueryRow(ctx, "SELECT last_run_on IS NULL FROM webhooks WHERE id = $1", late.ID).Scan(&waits); err != nil {
			t.Fatal(err)
		}
		if !ran || !waits {
			t.Errorf("early is marked for today: %v, late waits: %v", ran, waits)
		}
		ben.want(204, "DELETE", hooks+"/"+early.ID, nil, nil)
		ben.want(204, "DELETE", hooks+"/"+late.ID, nil, nil)
	})

	t.Run("the send at the time of day", func(t *testing.T) {
		fresh()
		if n := due(clock(today, 7, 29)); n != 0 {
			t.Fatalf("before the time: %d sends", n)
		}
		// The webhook that is off gets nothing, and the other household
		// has no entry on its plan for today.
		if n := due(clock(today, 7, 30)); n != 1 {
			t.Fatalf("at the time: %d sends", n)
		}
		body := hook.wait(t, "/plan", 1)[0]
		house, _ := body["household"].(map[string]any)
		named, _ := body["webhook"].(map[string]any)
		if body["event"] != "mealPlan.today" || body["test"] != false || body["day"] != date(today) ||
			house["id"] != benMe.Household.ID || house["name"] != "Smiths" || named["id"] != morning.ID || named["name"] != "Kitchen display" {
			t.Errorf("data: %v", body)
		}
		// The entries of the day. The entry for the week is not there.
		var got []string
		entries, _ := body["entries"].([]any)
		for _, raw := range entries {
			entry, _ := raw.(map[string]any)
			text := fmt.Sprint(entry["entryType"], "|", entry["title"], "|", entry["note"], "|", entry["recipeScale"])
			if recipe, ok := entry["recipe"].(map[string]any); ok {
				text += fmt.Sprint("|", recipe["name"], "|", recipe["description"], "|", recipe["url"])
				if recipe["id"] != soup.ID || recipe["slug"] != soup.Slug {
					t.Errorf("recipe: %v", recipe)
				}
			}
			got = append(got, text)
		}
		want := []string{"lunch|Leftovers||1", "dinner||With bread|2|Tomato soup|Warm.|" + testBaseURL + "/recipe/" + soup.Slug}
		if len(got) != 2 || !(got[0] == want[0] && got[1] == want[1] || got[0] == want[1] && got[1] == want[0]) {
			t.Errorf("entries: %q", got)
		}
		if w := settled(ben, morning.ID); w.LastProblem != "" || w.LastStatus != 0 || time.Since(*w.LastSentAt) > time.Minute {
			t.Errorf("result: %+v", w)
		}

		// One time a day.
		if n := due(clock(today, 7, 31)); n != 0 {
			t.Errorf("a minute later: %d sends", n)
		}
		// The other household puts a meal on its plan after the server
		// looked. The next send is tomorrow.
		joe.want(201, "POST", "/api/v1/meal-plan/entries", obj{"day": date(today), "entryType": "dinner", "title": "Stew"}, nil)
		if n := due(clock(today, 12, 0)); n != 0 {
			t.Errorf("at noon: %d sends", n)
		}
		if got := hook.at("/theirs"); len(got) != 0 {
			t.Errorf("the other household: %v", got)
		}

		// In the evening: an address that fails one time gets a second
		// try, and an address that says "not found" gets none.
		if n := due(clock(today, 18, 0)); n != 2 {
			t.Fatalf("in the evening: %d sends", n)
		}
		hook.wait(t, "/flaky", 2)
		if w := settled(ben, flaky.ID); w.LastProblem != "" {
			t.Errorf("flaky: %+v", w)
		}
		if w := settled(ben, gone.ID); w.LastProblem != "status" || w.LastStatus != 404 {
			t.Errorf("gone: %+v", w)
		}
		if got := hook.at("/gone"); len(got) != 1 {
			t.Errorf("gone got %d requests", len(got))
		}

		// The next day has its own plan.
		if n := due(clock(tomorrow, 7, 30)); n != 1 {
			t.Fatalf("tomorrow: %d sends", n)
		}
		next := hook.wait(t, "/plan", 2)[1]
		entries, _ = next["entries"].([]any)
		first, _ := entries[0].(map[string]any)
		if next["day"] != date(tomorrow) || len(entries) != 1 || first["title"] != "Pizza" || first["recipe"] != nil {
			t.Errorf("tomorrow: %v", next)
		}
		if got := hook.at("/off"); len(got) != 0 {
			t.Errorf("the webhook that is off: %v", got)
		}
	})

	t.Run("the worker", func(t *testing.T) {
		data := []byte(`{"event":"mealPlan.today"}`)
		deliver := func(id string, last bool) bool {
			t.Helper()
			again, err := e.integrations.Deliver(ctx, mustUUID(t, id), data, last)
			if err != nil {
				t.Fatal(err)
			}
			return again
		}
		point := func(w webhook, path string, enabled bool) {
			t.Helper()
			ben.want(200, "PUT", hooks+"/"+w.ID, obj{"name": w.Name, "url": hook.URL + path, "enabled": enabled, "time": w.Time}, nil)
			if _, err := e.pool.Exec(ctx, "UPDATE webhooks SET last_sent_at = NULL, last_problem = '', last_status = 0 WHERE id = $1", w.ID); err != nil {
				t.Fatal(err)
			}
		}
		// A webhook that a person turned off or deleted after the plan of
		// the send was made gets nothing.
		point(gone, "/late", false)
		if again := deliver(gone.ID, false); again || len(hook.at("/late")) != 0 {
			t.Errorf("a webhook that is off: again %v, requests %v", again, hook.at("/late"))
		}
		if again := deliver("019b0000-0000-7000-8000-000000000000", false); again {
			t.Error("a webhook that is gone wants a second try")
		}
		// An address with an error of its own: the worker tries later and
		// writes nothing down. After the last try it writes the problem down.
		point(gone, "/fail", true)
		if again := deliver(gone.ID, false); !again || one(ben, gone.ID).LastSentAt != nil {
			t.Errorf("a first try: again %v, %+v", again, one(ben, gone.ID))
		}
		if again := deliver(gone.ID, true); again {
			t.Error("the last try wants one more")
		}
		if w := one(ben, gone.ID); w.LastSentAt == nil || w.LastProblem != "status" || w.LastStatus != 500 {
			t.Errorf("after the last try: %+v", w)
		}
		// An address that the server must not call gets no second try.
		ben.want(200, "PUT", hooks+"/"+gone.ID, obj{"name": "Gone", "url": "http://10.1.2.3/hook", "enabled": true, "time": "18:00"}, nil)
		if again := deliver(gone.ID, false); again {
			t.Error("a blocked address wants a second try")
		}
		if w := one(ben, gone.ID); w.LastProblem != "blocked" {
			t.Errorf("blocked: %+v", w)
		}
		// A good send after a bad one clears the problem.
		point(gone, "/fine", true)
		if _, err := e.pool.Exec(ctx, "UPDATE webhooks SET last_problem = 'status', last_status = 500 WHERE id = $1", gone.ID); err != nil {
			t.Fatal(err)
		}
		deliver(gone.ID, false)
		if w := one(ben, gone.ID); w.LastSentAt == nil || w.LastProblem != "" || w.LastStatus != 0 || len(hook.at("/fine")) != 1 {
			t.Errorf("after a good send: %+v", w)
		}
	})

	t.Run("send a test", func(t *testing.T) {
		var res sendResult
		// The test goes also for a webhook that is off, with "test": true.
		ben.want(200, "POST", hooks+"/"+off.ID+"/test", nil, &res)
		if !res.OK || res.Problem != "" {
			t.Errorf("result: %+v", res)
		}
		got := hook.at("/off2")
		if len(got) != 1 || got[0]["test"] != true || got[0]["day"] != date(time.Now().In(testZone)) || got[0]["event"] != "mealPlan.today" {
			t.Fatalf("test data: %v", got)
		}
		if entries, _ := got[0]["entries"].([]any); len(entries) != 2 {
			t.Errorf("entries: %v", got[0]["entries"])
		}
		// A test does not change the result of the daily send.
		if w := one(ben, off.ID); w.LastSentAt != nil {
			t.Errorf("after a test: %+v", w)
		}
		// The other household has a plan with one entry for today.
		var theirRes sendResult
		joe.want(200, "POST", hooks+"/"+theirs.ID+"/test", nil, &theirRes)
		if got := hook.at("/theirs"); !theirRes.OK || len(got) != 1 || len(got[0]["entries"].([]any)) != 1 {
			t.Errorf("their test: %+v %v", theirRes, got)
		}
		var failed sendResult
		ben.want(200, "PUT", hooks+"/"+off.ID, obj{"name": "Off", "url": hook.URL + "/fail", "enabled": false, "time": "07:30"}, nil)
		ben.want(200, "POST", hooks+"/"+off.ID+"/test", nil, &failed)
		if failed.OK || failed.Problem != "status" || failed.Status != 500 {
			t.Errorf("failed: %+v", failed)
		}
		var blocked sendResult
		ben.want(200, "PUT", hooks+"/"+off.ID, obj{"name": "Off", "url": "http://192.168.1.10/hook", "enabled": false, "time": "07:30"}, nil)
		ben.want(200, "POST", hooks+"/"+off.ID+"/test", nil, &blocked)
		if blocked.OK || blocked.Problem != "blocked" {
			t.Errorf("blocked: %+v", blocked)
		}
		ann.want(200, "POST", hooks+"/"+off.ID+"/test", nil, nil)
		anon.want(401, "POST", hooks+"/"+off.ID+"/test", nil, nil)
	})

	t.Run("the most webhooks and delete", func(t *testing.T) {
		var l list
		ben.want(200, "GET", hooks, nil, &l)
		for i := len(l.Items); i < 20; i++ {
			ben.want(201, "POST", hooks, obj{"name": fmt.Sprintf("More %02d", i), "url": hook.URL, "enabled": false, "time": "12:00"}, nil)
		}
		ben.want(409, "POST", hooks, obj{"name": "One more", "url": hook.URL, "enabled": false, "time": "12:00"}, nil)
		ben.want(204, "DELETE", hooks+"/"+off.ID, nil, nil)
		ben.want(404, "DELETE", hooks+"/"+off.ID, nil, nil)
		ben.want(404, "POST", hooks+"/"+off.ID+"/test", nil, nil)
		ben.want(201, "POST", hooks, obj{"name": "One more", "url": hook.URL, "enabled": false, "time": "12:00"}, nil)
	})
}
