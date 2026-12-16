package server

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestNotifiers(t *testing.T) {
	e := newEnv(t, true)
	ctx := context.Background()
	ben, _ := e.setup(t, "ben") // admin
	ann, annMe := e.join(t, ben, "ann")
	var other struct{ ID string }
	ben.want(201, "POST", "/api/v1/groups/self/households", obj{"name": "Neighbors"}, &other)
	joe := e.otherHousehold(t, ben, other.ID, "joe") // the same group, another household, no full name
	if _, err := e.pool.Exec(ctx, "UPDATE users SET can_manage_household = true WHERE username = 'joe'"); err != nil {
		t.Fatal(err)
	}
	anon := newClient(t, e.url)
	hook := newReceiver(t)
	const notifiers = "/api/v1/notifiers"
	// address is a Shoutrrr address that posts {"title", "message"} as JSON
	// to the receiver.
	host := strings.TrimPrefix(hook.URL, "http://")
	address := func(path string) string {
		return "generic://" + host + path + "?template=json&disabletls=yes"
	}

	type notifier struct {
		ID, Name, Service, LastProblem, LastDetail string
		URL                                        string `json:"url"`
		Enabled                                    bool
		Events                                     []string
		LastSentAt                                 *time.Time
	}
	type list struct {
		Items      []notifier
		EventTypes []string
		Services   []string
	}
	type result struct {
		OK              bool
		Problem, Detail string
	}
	one := func(id string) notifier {
		t.Helper()
		var l list
		ben.want(200, "GET", notifiers, nil, &l)
		for _, n := range l.Items {
			if n.ID == id {
				return n
			}
		}
		t.Fatalf("no notifier %s", id)
		return notifier{}
	}
	// messages returns the title and the text of the messages at a path.
	messages := func(path string, n int) []string {
		t.Helper()
		var out []string
		for _, body := range hook.wait(t, path, n) {
			out = append(out, fmt.Sprint(body["title"], " | ", body["message"]))
		}
		return out
	}

	// waitFor waits until a message at a path is the text.
	waitFor := func(path, text string) {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for {
			for _, body := range hook.at(path) {
				if fmt.Sprint(body["title"], " | ", body["message"]) == text {
					return
				}
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s got no %q in %v", path, text, hook.at(path))
			}
			time.Sleep(50 * time.Millisecond)
		}
	}

	var kitchen, every, off, theirs notifier
	t.Run("make and change", func(t *testing.T) {
		ann.want(403, "GET", notifiers, nil, nil)
		ann.want(403, "POST", notifiers, obj{"name": "Mine", "url": address("/x"), "enabled": true, "events": []string{}}, nil)
		anon.want(401, "GET", notifiers, nil, nil)

		ben.want(201, "POST", notifiers, obj{"name": " Kitchen ", "url": address("/kitchen"), "enabled": true,
			"events": []string{"recipe.created", "recipe.deleted", "mealPlan.created", "tag.deleted", "user.signup", "recipe.created"}}, &kitchen)
		if kitchen.Name != "Kitchen" || kitchen.Service != "generic" || kitchen.URL != "" || !kitchen.Enabled ||
			fmt.Sprint(kitchen.Events) != "[recipe.created recipe.deleted mealPlan.created tag.deleted user.signup]" || kitchen.LastSentAt != nil {
			t.Errorf("kitchen: %+v", kitchen)
		}
		all := []string{}
		var l list
		ben.want(200, "GET", notifiers, nil, &l)
		all = append(all, l.EventTypes...)
		if len(l.EventTypes) != 22 || l.EventTypes[0] != "recipe.created" || l.EventTypes[21] != "user.signup" {
			t.Errorf("event types: %v", l.EventTypes)
		}
		services := strings.Join(l.Services, " ")
		if !strings.Contains(services, "ntfy") || !strings.Contains(services, "discord") || !strings.Contains(services, "generic") || strings.Contains(services, "logger") {
			t.Errorf("services: %v", l.Services)
		}
		ben.want(201, "POST", notifiers, obj{"name": "Everything", "url": address("/every"), "enabled": true, "events": all}, &every)
		ben.want(201, "POST", notifiers, obj{"name": "Off", "url": address("/off"), "enabled": false, "events": all}, &off)
		joe.want(201, "POST", notifiers, obj{"name": "Theirs", "url": address("/theirs"), "enabled": true, "events": all}, &theirs)

		for _, bad := range []obj{
			{"name": "x", "url": "https://example.com/x", "enabled": true, "events": []string{}},
			{"name": "x", "url": "nonsense", "enabled": true, "events": []string{}},
			{"name": "x", "url": "logger://", "enabled": true, "events": []string{}},
			{"name": "x", "enabled": true, "events": []string{}},
			{"name": "x", "url": address("/x"), "enabled": true, "events": []string{"recipe.eaten"}},
			{"name": " ", "url": address("/x"), "enabled": true, "events": []string{}},
		} {
			ben.want(422, "POST", notifiers, bad, nil)
		}

		ben.want(200, "GET", notifiers, nil, &l)
		var names []string
		for _, n := range l.Items {
			names = append(names, n.Name)
		}
		if fmt.Sprint(names) != "[Everything Kitchen Off]" {
			t.Errorf("list: %v", names)
		}
		joe.want(404, "PUT", notifiers+"/"+kitchen.ID, obj{"name": "x", "enabled": true, "events": []string{}}, nil)
		joe.want(404, "DELETE", notifiers+"/"+kitchen.ID, nil, nil)
		joe.want(404, "POST", notifiers+"/"+kitchen.ID+"/test", nil, nil)

		// A change without an address keeps the address.
		var changed notifier
		ben.want(200, "PUT", notifiers+"/"+off.ID, obj{"name": "Still off", "enabled": false, "events": []string{"recipe.created"}}, &changed)
		if changed.Name != "Still off" || changed.Enabled || fmt.Sprint(changed.Events) != "[recipe.created]" {
			t.Errorf("changed: %+v", changed)
		}
		var url string
		if err := e.pool.QueryRow(ctx, "SELECT url FROM notifiers WHERE id = $1", off.ID).Scan(&url); err != nil || url != address("/off") {
			t.Errorf("address: %q %v", url, err)
		}
		ben.want(422, "PUT", notifiers+"/"+off.ID, obj{"name": "Still off", "url": "nonsense", "enabled": false, "events": []string{}}, nil)
	})

	t.Run("events", func(t *testing.T) {
		var soup struct{ ID, Slug string }
		ben.want(201, "POST", "/api/v1/recipes", obj{"name": "Tomato soup"}, &soup)
		got := messages("/kitchen", 1)
		if want := `New recipe | Ben added the recipe "Tomato soup".` + "\n" + testBaseURL + "/recipe/" + soup.Slug; got[0] != want {
			t.Errorf("message: %q, want %q", got[0], want)
		}
		// The kitchen does not ask for changes. Everything does.
		ben.want(200, "PUT", "/api/v1/recipes/"+soup.ID, obj{"name": "Tomato soup", "description": "Warm."}, nil)
		got = messages("/every", 2)
		if !strings.HasPrefix(got[1], `Recipe changed | Ben changed the recipe "Tomato soup".`) {
			t.Errorf("every: %q", got)
		}

		ann.want(201, "POST", "/api/v1/meal-plan/entries", obj{"day": "2026-12-14", "entryType": "dinner", "recipeId": soup.ID}, nil)
		got = messages("/kitchen", 2)
		if want := `Meal plan: new entry | Ann put "Tomato soup" for dinner on 2026-12-14 on the meal plan.` + "\n" + testBaseURL + "/planner"; got[1] != want {
			t.Errorf("meal plan: %q, want %q", got[1], want)
		}

		var tag struct{ ID string }
		ben.want(201, "POST", "/api/v1/tags", obj{"name": "Quick"}, &tag)
		ben.want(204, "DELETE", "/api/v1/tags/"+tag.ID, nil, nil)
		got = messages("/kitchen", 3)
		if got[2] != `Tag deleted | Ben deleted the tag "Quick".` {
			t.Errorf("tag: %q", got[2])
		}

		e.join(t, ben, "amy")
		got = messages("/kitchen", 4)
		if got[3] != "New person | Amy joined the household." {
			t.Errorf("signup: %q", got[3])
		}

		ben.want(204, "DELETE", "/api/v1/recipes/"+soup.ID, nil, nil)
		got = messages("/kitchen", 5)
		if got[4] != `Recipe deleted | Ben deleted the recipe "Tomato soup".` {
			t.Errorf("delete: %q", got[4])
		}

		var list struct{ ID string }
		ben.want(201, "POST", "/api/v1/shopping-lists", obj{"name": "Market"}, &list)
		waitFor("/every", `New shopping list | Ben made the shopping list "Market".`+"\n"+testBaseURL+"/shopping/"+list.ID)
		ben.want(200, "PUT", "/api/v1/shopping-lists/"+list.ID, obj{"name": "Farmers market"}, nil)
		waitFor("/every", `Shopping list changed | Ben changed the shopping list "Farmers market".`+"\n"+testBaseURL+"/shopping/"+list.ID)
		var book struct{ ID, Slug string }
		ben.want(201, "POST", "/api/v1/cookbooks", obj{"name": "Soups"}, &book)
		waitFor("/every", `New cookbook | Ben made the cookbook "Soups".`+"\n"+testBaseURL+"/recipes?cookbook="+book.Slug)
		var label struct{ ID string }
		ben.want(201, "POST", "/api/v1/labels", obj{"name": "Produce"}, &label)
		waitFor("/every", `New label | Ben made the label "Produce".`)

		// The other household changes nothing of ours, and its notifier
		// hears nothing of ours.
		joe.want(201, "POST", "/api/v1/recipes", obj{"name": "Stew"}, nil)
		theirsGot := messages("/theirs", 1)
		if len(theirsGot) != 1 || !strings.HasPrefix(theirsGot[0], `New recipe | joe added the recipe "Stew".`) {
			t.Errorf("theirs: %q", theirsGot)
		}
		// Give the workers a moment to send what they should not.
		time.Sleep(500 * time.Millisecond)
		for _, m := range hook.at("/kitchen") {
			if strings.Contains(fmt.Sprint(m["message"]), "Stew") {
				t.Errorf("kitchen got joe's recipe: %v", m)
			}
		}
		if got := hook.at("/off"); len(got) != 0 {
			t.Errorf("the notifier that is off: %v", got)
		}
		if n := one(kitchen.ID); n.LastSentAt == nil || n.LastProblem != "" {
			t.Errorf("kitchen result: %+v", n)
		}
	})

	t.Run("send a test", func(t *testing.T) {
		var res result
		// A test goes also when the notifier is off.
		ben.want(200, "POST", notifiers+"/"+off.ID+"/test", nil, &res)
		if !res.OK || res.Problem != "" {
			t.Errorf("test: %+v", res)
		}
		got := hook.wait(t, "/off", 1)
		if got[0]["title"] != "Test from Mealie" || got[0]["message"] != `This is a test of the notifier "Still off".` {
			t.Errorf("test message: %v", got[0])
		}

		// The service says no. The detail does not have the address in it.
		const secret = "s3cretT0ken"
		var failing notifier
		ben.want(201, "POST", notifiers, obj{"name": "Failing", "url": address("/fail") + "&secret=" + secret, "enabled": true, "events": []string{}}, &failing)
		ben.want(200, "POST", notifiers+"/"+failing.ID+"/test", nil, &res)
		if res.OK || res.Problem != "failed" || res.Detail == "" || strings.Contains(res.Detail, secret) || strings.Contains(res.Detail, host) {
			t.Errorf("failing: %+v", res)
		}

		// The server does not connect to private addresses.
		var private notifier
		ben.want(201, "POST", notifiers, obj{"name": "Private", "url": "generic://10.0.0.1/x?template=json&disabletls=yes", "enabled": true, "events": []string{}}, &private)
		ben.want(200, "POST", notifiers+"/"+private.ID+"/test", nil, &res)
		if res.OK || res.Problem != "blocked" {
			t.Errorf("private: %+v", res)
		}
		ben.want(204, "DELETE", notifiers+"/"+private.ID, nil, nil)
		// Services that take a host of their own go through the guard too,
		// over HTTP or not.
		for _, address := range []string{
			"ntfy://192.168.1.1/kitchen?scheme=http",
			"gotify://10.0.0.2/Aabcdefghijklmn",
			"matrix://user:pass@10.0.0.3/?rooms=!room:example.com",
			"smtp://user:pass@10.0.0.4:25/?from=a@example.com&to=b@example.com",
			"mqtt://10.0.0.5:1883/kitchen",
		} {
			var n notifier
			ben.want(201, "POST", notifiers, obj{"name": "Home", "url": address, "enabled": true, "events": []string{}}, &n)
			ben.want(200, "POST", notifiers+"/"+n.ID+"/test", nil, &res)
			if res.OK || res.Problem != "blocked" {
				t.Errorf("%s: %+v", n.Service, res)
			}
			ben.want(204, "DELETE", notifiers+"/"+n.ID, nil, nil)
		}
		ben.want(204, "DELETE", notifiers+"/"+failing.ID, nil, nil)
	})

	t.Run("a failed message is tried again, and written down at the last try", func(t *testing.T) {
		var failing notifier
		ben.want(201, "POST", notifiers, obj{"name": "Failing", "url": address("/fail"), "enabled": true, "events": []string{"recipe.created"}}, &failing)
		id := uuid.MustParse(failing.ID)
		again, err := e.integrations.Notify(ctx, id, "recipe.created", "T", "B", false)
		if err != nil || !again {
			t.Errorf("first try: again %v, %v", again, err)
		}
		if n := one(failing.ID); n.LastSentAt != nil {
			t.Errorf("written before the last try: %+v", n)
		}
		again, err = e.integrations.Notify(ctx, id, "recipe.created", "T", "B", true)
		if err != nil || again {
			t.Errorf("last try: again %v, %v", again, err)
		}
		if n := one(failing.ID); n.LastSentAt == nil || n.LastProblem != "failed" || n.LastDetail == "" {
			t.Errorf("after the last try: %+v", n)
		}
		// An event that the notifier does not ask for, and a notifier that
		// is gone, send nothing.
		before := len(hook.at("/fail"))
		if again, err := e.integrations.Notify(ctx, id, "tag.created", "T", "B", true); err != nil || again {
			t.Errorf("not asked: %v %v", again, err)
		}
		ben.want(204, "DELETE", notifiers+"/"+failing.ID, nil, nil)
		if again, err := e.integrations.Notify(ctx, id, "recipe.created", "T", "B", true); err != nil || again {
			t.Errorf("gone: %v %v", again, err)
		}
		if after := len(hook.at("/fail")); after != before {
			t.Errorf("sent %d more", after-before)
		}
	})

	t.Run("at most 20", func(t *testing.T) {
		var l list
		ben.want(200, "GET", notifiers, nil, &l)
		for i := len(l.Items); i < 20; i++ {
			ben.want(201, "POST", notifiers, obj{"name": fmt.Sprint("N", i), "url": address("/n"), "enabled": false, "events": []string{}}, nil)
		}
		ben.want(409, "POST", notifiers, obj{"name": "One more", "url": address("/n"), "enabled": false, "events": []string{}}, nil)
		ben.want(204, "DELETE", notifiers+"/"+every.ID, nil, nil)
		ben.want(404, "DELETE", notifiers+"/"+every.ID, nil, nil)
		_ = annMe
	})
}
