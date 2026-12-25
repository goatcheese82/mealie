package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/goatcheese82/mealie/server/internal/mstodo"
	"github.com/goatcheese82/mealie/server/internal/mstodo/mstodotest"
)

type todoLink struct {
	ID           string
	ListID       string
	ListName     string
	TodoListID   string
	TodoListName string
	SyncedAt     *time.Time
	Problem      string
	Detail       string
	Push         bool
}

type todoStatus struct {
	Enabled     bool
	RedirectURI string
	Account     *struct {
		Name    string
		Problem string
	}
	Items []todoLink
}

const todoAPI = "/api/v1/microsoft-todo"

// visit opens an address of the server as a browser does, and does not
// follow the answer to another address. It returns the status and the
// address that the answer sends the browser to.
func (c *client) visit(path string) (status int, location string) {
	c.t.Helper()
	browser := &http.Client{Jar: c.http.Jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := browser.Get(c.base + path)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, res.Body)
	return res.StatusCode, res.Header.Get("Location")
}

// connect signs a person in at the stand-in for Microsoft, and returns
// the page that the browser ends at.
func connectTodo(t *testing.T, c *client, code string) string {
	t.Helper()
	status, to := c.visit(todoAPI + "/connect")
	if status != 302 {
		t.Fatalf("connect: status %d", status)
	}
	signIn, err := url.Parse(to)
	if err != nil {
		t.Fatal(err)
	}
	status, page := c.visit(mstodo.CallbackPath + "?code=" + code + "&state=" + signIn.Query().Get("state"))
	if status != 302 {
		t.Fatalf("callback: status %d", status)
	}
	return page
}

func TestMicrosoftTodo(t *testing.T) {
	ms := mstodotest.New(t)
	e := newEnvConfig(t, envConfig{allowSignup: true, microsoft: ms, todoPush: true})
	ctx := context.Background()
	ben, _ := e.setup(t, "ben")
	ann, _ := e.join(t, ben, "ann") // the same household, cannot manage it
	var other struct{ ID string }
	ben.want(201, "POST", "/api/v1/groups/self/households", obj{"name": "Neighbors"}, &other)
	joe := e.otherHousehold(t, ben, other.ID, "joe") // the same group, another household
	if _, err := e.pool.Exec(ctx, "UPDATE users SET can_manage_household = true WHERE username = 'joe'"); err != nil {
		t.Fatal(err)
	}
	eve := newClient(t, e.url) // another group
	eve.want(201, "POST", "/api/v1/auth/register", account("eve"), nil)
	anon := newClient(t, e.url)

	create := func(c *client, path string, body obj) string {
		t.Helper()
		var out struct{ ID string }
		c.want(201, "POST", path, body, &out)
		return out.ID
	}
	create(ben, "/api/v1/units", obj{"name": "cup", "pluralName": "cups"})
	create(ben, "/api/v1/foods", obj{"name": "milk"})
	create(ben, "/api/v1/foods", obj{"name": "egg", "pluralName": "eggs"})
	lists := "/api/v1/shopping-lists"
	get := func(c *client, id string) shopList {
		t.Helper()
		var out shopList
		c.want(200, "GET", lists+"/"+id, nil, &out)
		return out
	}
	add := func(c *client, id string, notes ...string) {
		t.Helper()
		items := make([]obj, len(notes))
		for i, note := range notes {
			items[i] = obj{"note": note}
		}
		c.want(200, "POST", lists+"/"+id+"/items", obj{"items": items}, nil)
	}
	status := func(c *client) todoStatus {
		t.Helper()
		var out todoStatus
		c.want(200, "GET", todoAPI, nil, &out)
		return out
	}
	// look looks at a link now, and wants a look that worked.
	look := func(c *client, linkID string) {
		t.Helper()
		var out todoLink
		c.want(200, "POST", todoAPI+"/links/"+linkID+"/sync", nil, &out)
		if out.Problem != "" || out.SyncedAt == nil {
			t.Fatalf("the look did not work: %+v", out)
		}
	}
	// settle looks until the two lists stay as they are.
	settle := func(c *client, linkID string) {
		t.Helper()
		look(c, linkID)
		look(c, linkID)
	}
	// texts gives the items of a shopping list as the app shows them.
	texts := func(l shopList) string {
		t.Helper()
		return mealieText(t, ben, l.ID)
	}

	groceries := create(ben, lists, obj{"name": "Groceries"})
	theirs := create(joe, lists, obj{"name": "Theirs"})
	shop := ms.AddList("Shopping")

	t.Run("only a manager", func(t *testing.T) {
		anon.want(401, "GET", todoAPI, nil, nil)
		ann.want(403, "GET", todoAPI, nil, nil)
		ann.want(403, "GET", todoAPI+"/lists", nil, nil)
		ann.want(403, "POST", todoAPI+"/links", obj{"listId": groceries}, nil)
		ann.want(403, "DELETE", todoAPI+"/account", nil, nil)
		if code, _ := ann.visit(todoAPI + "/connect"); code != 403 {
			t.Errorf("connect for a person who cannot manage: status %d", code)
		}
		if code, _ := anon.visit(todoAPI + "/connect"); code != 401 {
			t.Errorf("connect without a sign-in: status %d", code)
		}
		// The callback sends the browser to a page of the app.
		if code, to := anon.visit(mstodo.CallbackPath + "?code=good&state=x"); code != 302 || to != "/household/microsoft-todo?error=session" {
			t.Errorf("callback without a sign-in: %d %q", code, to)
		}
		if code, to := ann.visit(mstodo.CallbackPath + "?code=good&state=x"); code != 302 || to != "/household/microsoft-todo?error=session" {
			t.Errorf("callback for a person who cannot manage: %d %q", code, to)
		}
	})

	t.Run("no account", func(t *testing.T) {
		st := status(ben)
		if !st.Enabled || st.RedirectURI != testBaseURL+mstodo.CallbackPath || st.Account != nil || st.Items == nil || len(st.Items) != 0 {
			t.Fatalf("status: %+v", st)
		}
		ben.want(409, "GET", todoAPI+"/lists", nil, nil)
		ben.want(409, "POST", todoAPI+"/links", obj{"listId": groceries, "todoListId": shop}, nil)
		ben.want(404, "DELETE", todoAPI+"/account", nil, nil)
	})

	t.Run("connect", func(t *testing.T) {
		code, to := ben.visit(todoAPI + "/connect")
		signIn, err := url.Parse(to)
		if code != 302 || err != nil || !strings.HasPrefix(to, ms.URL+"/common/oauth2/v2.0/authorize?") {
			t.Fatalf("connect: %d %q", code, to)
		}
		q := signIn.Query()
		if q.Get("client_id") != "client" || q.Get("response_type") != "code" || q.Get("redirect_uri") != testBaseURL+mstodo.CallbackPath ||
			!strings.Contains(q.Get("scope"), "Tasks.ReadWrite") || !strings.Contains(q.Get("scope"), "offline_access") || len(q.Get("state")) < 32 {
			t.Fatalf("the address of the sign-in: %v", q)
		}
		// state starts a sign-in and gives its state.
		state := func() string {
			t.Helper()
			_, to := ben.visit(todoAPI + "/connect")
			u, err := url.Parse(to)
			if err != nil {
				t.Fatal(err)
			}
			return u.Query().Get("state")
		}
		for _, c := range []struct{ query, want string }{
			// The answer of a sign-in that another browser started.
			{"code=good&state=other", "state"},
			{"code=good", "state"},
			{"state=STATE", "state"},
			{"error=access_denied&state=STATE", "denied"},
			{"error=server_error&state=STATE", "failed"},
		} {
			query := strings.ReplaceAll(c.query, "STATE", state())
			if code, to := ben.visit(mstodo.CallbackPath + "?" + query); code != 302 || to != "/household/microsoft-todo?error="+c.want {
				t.Errorf("callback?%s: %d %q", c.query, code, to)
			}
		}
		// An answer takes the state away, so a state works one time.
		used := state()
		ben.visit(mstodo.CallbackPath + "?error=access_denied&state=" + used)
		if code, to := ben.visit(mstodo.CallbackPath + "?code=good&state=" + used); code != 302 || to != "/household/microsoft-todo?error=state" {
			t.Errorf("the state works two times: %d %q", code, to)
		}
		// A browser without the cookie of the sign-in, with the right state.
		used = state()
		if code, to := ann.visit(mstodo.CallbackPath + "?code=good&state=" + used); code != 302 || to != "/household/microsoft-todo?error=session" {
			t.Errorf("the state of another person: %d %q", code, to)
		}
		if to := connectTodo(t, ben, "old"); to != "/household/microsoft-todo?error=refused" {
			t.Errorf("a code that Microsoft refuses: %q", to)
		}
		if st := status(ben); st.Account != nil {
			t.Fatalf("an account after sign-ins that failed: %+v", st.Account)
		}

		if to := connectTodo(t, ben, "good"); to != "/household/microsoft-todo?connected=1" {
			t.Fatalf("connect: %q", to)
		}
		st := status(ben)
		if st.Account == nil || st.Account.Name != "ben@example.com" || st.Account.Problem != "" {
			t.Fatalf("status: %+v", st.Account)
		}
		// The account is of one household.
		if st := status(joe); st.Account != nil || len(st.Items) != 0 {
			t.Errorf("another household sees the account: %+v", st)
		}
		if st := status(eve); st.Account != nil {
			t.Errorf("another group sees the account: %+v", st)
		}
		joe.want(409, "GET", todoAPI+"/lists", nil, nil)
	})

	type todoLists struct {
		Items []struct {
			ID, Name                string
			Default, Shared, Linked bool
		}
	}
	t.Run("lists of the account", func(t *testing.T) {
		var out todoLists
		ben.want(200, "GET", todoAPI+"/lists", nil, &out)
		if len(out.Items) != 2 || out.Items[0].Name != "Tasks" || !out.Items[0].Default || out.Items[1].ID != shop || out.Items[1].Linked {
			t.Fatalf("lists: %+v", out.Items)
		}
	})

	var link todoLink
	t.Run("link", func(t *testing.T) {
		add(ben, groceries, "paper towels", "bread")
		ben.want(200, "POST", lists+"/"+groceries+"/items", obj{"items": []obj{{"note": "old jam"}}}, nil)
		ben.want(200, "PUT", lists+"/"+groceries+"/checked", obj{"checked": true, "itemIds": []string{get(ben, groceries).item(t, "old jam").ID}}, nil)
		ms.Add(shop, "Bread")
		ms.Add(shop, "2 cups milk")
		ms.SetDone(shop, ms.Add(shop, "old tea"), true)

		ben.want(422, "POST", todoAPI+"/links", obj{"listId": groceries, "todoListId": "nothing"}, nil)
		// A shopping list of another household.
		ben.want(404, "POST", todoAPI+"/links", obj{"listId": theirs, "todoListId": shop}, nil)
		ben.want(201, "POST", todoAPI+"/links", obj{"listId": groceries, "todoListId": shop}, &link)
		if link.ListID != groceries || link.ListName != "Groceries" || link.TodoListID != shop || link.TodoListName != "Shopping" || link.Problem != "" {
			t.Fatalf("link: %+v", link)
		}
		settle(ben, link.ID)
		// The first look puts the items of each list on the other one too.
		// The same item on the two lists stays one item.
		if got := texts(get(ben, groceries)); got != "2 cups milk, [x] old jam, bread, paper towels" {
			t.Errorf("Mealie has %q", got)
		}
		if got := ms.Text(shop); got != "2 cups milk, Bread, [x] old tea, paper towels" {
			t.Errorf("Microsoft To Do has %q", got)
		}
		// The text of a task became a quantity, a unit and a food.
		if it := get(ben, groceries).item(t, "milk"); it.Quantity != 2 || it.Unit == nil || it.Unit.Name != "cup" {
			t.Errorf("the item for a task: %+v", it)
		}
		// A new task says where it comes from.
		for _, task := range ms.Tasks(shop) {
			if task.Title == "paper towels" && task.Linked != testBaseURL+"/shopping/"+groceries {
				t.Errorf("the task links to %q", task.Linked)
			}
		}

		st := status(ben)
		if len(st.Items) != 1 || st.Items[0].ID != link.ID || st.Items[0].SyncedAt == nil || !st.Items[0].Push {
			t.Fatalf("status: %+v", st.Items)
		}
		var all todoLists
		ben.want(200, "GET", todoAPI+"/lists", nil, &all)
		if !all.Items[1].Linked {
			t.Errorf("the list does not show its link: %+v", all.Items)
		}

		// One link for a shopping list, and one for a list of Microsoft To Do.
		ben.want(409, "POST", todoAPI+"/links", obj{"listId": groceries}, nil)
		second := create(ben, lists, obj{"name": "Hardware"})
		ben.want(409, "POST", todoAPI+"/links", obj{"listId": second, "todoListId": shop}, nil)

		// Without a list, the server makes one with the name of the shopping list.
		var made todoLink
		ben.want(201, "POST", todoAPI+"/links", obj{"listId": second}, &made)
		if id := ms.ListID("Hardware"); id == "" || made.TodoListID != id || made.TodoListName != "Hardware" {
			t.Fatalf("the new list: %+v", made)
		}
		add(ben, second, "nails")
		settle(ben, made.ID)
		if got := ms.Text(made.TodoListID); got != "nails" {
			t.Errorf("the new list has %q", got)
		}
		ben.want(204, "DELETE", todoAPI+"/links/"+made.ID, nil, nil)
		ben.want(404, "DELETE", todoAPI+"/links/"+made.ID, nil, nil)
		// The two lists keep their items.
		if got := ms.Text(made.TodoListID); got != "nails" || len(get(ben, second).Items) != 1 {
			t.Errorf("the end of a link changed a list: %q", got)
		}
	})

	t.Run("a look without a change writes nothing", func(t *testing.T) {
		before := get(ben, groceries)
		tasks := ms.Tasks(shop)
		look(ben, link.ID)
		after := get(ben, groceries)
		if !slices.Equal(tasks, ms.Tasks(shop)) || len(before.Items) != len(after.Items) {
			t.Errorf("a look without a change changed a list")
		}
	})

	t.Run("changes go to the other side", func(t *testing.T) {
		// Mealie to Microsoft To Do.
		add(ben, groceries, "soap")
		list := get(ben, groceries)
		ben.want(200, "PUT", lists+"/"+groceries+"/checked", obj{"checked": true, "itemIds": []string{list.item(t, "bread").ID}}, nil)
		towels := list.item(t, "paper towels")
		ben.want(200, "PUT", lists+"/"+groceries+"/items/"+towels.ID, obj{"quantity": 3, "note": "paper towels", "checked": false}, nil)
		settle(ben, link.ID)
		if got := ms.Text(shop); got != "2 cups milk, 3 paper towels, [x] Bread, [x] old tea, soap" {
			t.Errorf("Microsoft To Do has %q", got)
		}

		// Microsoft To Do to Mealie.
		ms.Add(shop, "12 eggs")
		ms.SetDone(shop, ms.TaskID(shop, "soap"), true)
		ms.SetDone(shop, ms.TaskID(shop, "Bread"), false)
		ms.Rename(shop, ms.TaskID(shop, "2 cups milk"), "3 cups milk")
		settle(ben, link.ID)
		if got := texts(get(ben, groceries)); got != "12 eggs, 3 cups milk, 3 paper towels, [x] old jam, [x] soap, bread" {
			t.Errorf("Mealie has %q", got)
		}

		// A task that the list has already adds to the item.
		ms.Add(shop, "6 eggs")
		settle(ben, link.ID)
		if got := texts(get(ben, groceries)); !strings.Contains(got, "18 eggs") || strings.Count(got, "eggs") != 1 {
			t.Errorf("Mealie has %q", got)
		}
		if got := ms.Text(shop); !strings.Contains(got, "18 eggs") || strings.Count(got, "eggs") != 1 {
			t.Errorf("Microsoft To Do has %q", got)
		}

		// An item that is removed in Mealie goes off the other list. A task
		// that is deleted there checks the item: the link never deletes an
		// item of Mealie.
		ben.want(200, "DELETE", lists+"/"+groceries+"/items/"+get(ben, groceries).item(t, "egg").ID, nil, nil)
		ms.Delete(shop, ms.TaskID(shop, "3 cups milk"))
		settle(ben, link.ID)
		if got := texts(get(ben, groceries)); got != "3 paper towels, [x] 3 cups milk, [x] old jam, [x] soap, bread" {
			t.Errorf("Mealie has %q", got)
		}
		if got := ms.Text(shop); got != "3 paper towels, Bread, [x] old tea, [x] soap" {
			t.Errorf("Microsoft To Do has %q", got)
		}

		// The checked items go away in Mealie, and the tasks that are
		// ticked off stay in Microsoft To Do.
		ben.want(200, "DELETE", lists+"/"+groceries+"/checked-items", nil, nil)
		settle(ben, link.ID)
		if got := ms.Text(shop); got != "3 paper towels, Bread, [x] old tea, [x] soap" {
			t.Errorf("Microsoft To Do has %q", got)
		}
		if got := texts(get(ben, groceries)); got != "3 paper towels, bread" {
			t.Errorf("Mealie has %q", got)
		}
	})

	t.Run("another household", func(t *testing.T) {
		joe.want(404, "POST", todoAPI+"/links/"+link.ID+"/sync", nil, nil)
		joe.want(404, "DELETE", todoAPI+"/links/"+link.ID, nil, nil)
		eve.want(404, "DELETE", todoAPI+"/links/"+link.ID, nil, nil)
		if st := status(ben); len(st.Items) != 1 {
			t.Fatalf("another household ended the link: %+v", st.Items)
		}
		// Another household connects its own account and does not get the links.
		if to := connectTodo(t, joe, "good"); to != "/household/microsoft-todo?connected=1" {
			t.Fatalf("connect: %q", to)
		}
		if st := status(joe); st.Account == nil || len(st.Items) != 0 {
			t.Errorf("the other household: %+v", st)
		}
		// A shopping list of our household is not theirs to link.
		joe.want(404, "POST", todoAPI+"/links", obj{"listId": groceries}, nil)
		joe.want(204, "DELETE", todoAPI+"/account", nil, nil)
		if st := status(ben); st.Account == nil || len(st.Items) != 1 {
			t.Errorf("our account after the other household took its account away: %+v", st)
		}
		// The sign-in of joe gave a new refresh token to the stand-in, which
		// has one account. Ben signs in again and keeps the link.
		if to := connectTodo(t, ben, "good"); to != "/household/microsoft-todo?connected=1" {
			t.Fatalf("connect: %q", to)
		}
		if st := status(ben); len(st.Items) != 1 || st.Items[0].ID != link.ID {
			t.Fatalf("the same account lost its links: %+v", st.Items)
		}
		look(ben, link.ID)
	})

	t.Run("messages of Microsoft", func(t *testing.T) {
		subs := ms.Subscriptions()
		if len(subs) == 0 || subs[len(subs)-1].ListID != shop || len(subs[len(subs)-1].ClientState) < 32 {
			t.Fatalf("subscriptions: %+v", subs)
		}
		// The secret is not in an answer of the API.
		var raw map[string]any
		ben.want(200, "GET", todoAPI, nil, &raw)
		data, err := json.Marshal(raw)
		if err != nil {
			t.Fatal(err)
		}
		if text := strings.ToLower(string(data)); strings.Contains(text, subs[len(subs)-1].ClientState) || strings.Contains(text, "refresh") || strings.Contains(text, "secret") {
			t.Errorf("the status has a secret: %s", text)
		}
		for _, code := range ms.Notify(shop) {
			if code != 202 {
				t.Errorf("a message of Microsoft: status %d", code)
			}
		}
		// Messages from somebody else do nothing, and get the same answer.
		for _, body := range []string{
			`{"value":[{"subscriptionId":"` + subs[len(subs)-1].ID + `","clientState":"wrong"}]}`,
			`{"value":[{"subscriptionId":"nothing","clientState":"x"}]}`,
			`not json`, ``,
		} {
			res, err := http.Post(e.url+mstodo.NotifyPath, "application/json", strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			res.Body.Close()
			if res.StatusCode != 202 {
				t.Errorf("a message %q: status %d", body, res.StatusCode)
			}
		}
		// The validation of a new subscription.
		res, err := http.Post(e.url+mstodo.NotifyPath+"?validationToken="+url.QueryEscape("<b>abc</b> 1"), "text/plain", nil)
		if err != nil {
			t.Fatal(err)
		}
		echo, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != 200 || string(echo) != "<b>abc</b> 1" || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/plain") || res.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("validation: %d %q %q", res.StatusCode, echo, res.Header.Get("Content-Type"))
		}
	})

	t.Run("problems", func(t *testing.T) {
		var out todoLink
		ms.Add(shop, "salt")
		ms.Lock(func() { ms.Fail = 503 })
		ben.want(200, "POST", todoAPI+"/links/"+link.ID+"/sync", nil, &out)
		if out.Problem != "failed" || !strings.Contains(out.Detail, "503") || strings.Contains(out.Detail, "request-id") {
			t.Fatalf("a look while Microsoft is down: %+v", out)
		}
		ben.want(502, "GET", todoAPI+"/lists", nil, nil)
		// The next look sees the same changes.
		ms.Lock(func() { ms.Fail = 0 })
		settle(ben, link.ID)
		if got := texts(get(ben, groceries)); got != "3 paper towels, bread, salt" {
			t.Errorf("Mealie has %q", got)
		}

		// Microsoft does not know the access token any more: the server
		// gets a new one.
		ms.ExpireAccess()
		ben.want(200, "POST", todoAPI+"/links/"+link.ID+"/sync", nil, &out)
		if out.Problem != "failed" {
			t.Fatalf("a look with an old access token: %+v", out)
		}
		look(ben, link.ID)

		// Microsoft does not know the last look any more: all tasks come.
		ms.ExpireDelta()
		ms.Add(shop, "pepper")
		settle(ben, link.ID)
		if got := texts(get(ben, groceries)); got != "3 paper towels, bread, pepper, salt" {
			t.Errorf("Mealie has %q", got)
		}

		// The list is gone in Microsoft To Do.
		gone := create(ben, lists, obj{"name": "Gone"})
		var broken todoLink
		ben.want(201, "POST", todoAPI+"/links", obj{"listId": gone}, &broken)
		look(ben, broken.ID)
		ms.DeleteList(broken.TodoListID)
		ben.want(200, "POST", todoAPI+"/links/"+broken.ID+"/sync", nil, &out)
		if out.Problem != "list_gone" {
			t.Fatalf("a look at a list that is gone: %+v", out)
		}
		// A shopping list that is deleted takes its link with it.
		ben.want(204, "DELETE", lists+"/"+gone, nil, nil)
		if st := status(ben); len(st.Items) != 1 {
			t.Errorf("links after the shopping list is deleted: %+v", st.Items)
		}

		// Microsoft takes the sign-in no more. The first request finds
		// that the access token is refused, the next one asks for a new one.
		ms.ExpireAccess()
		ms.Lock(func() { ms.Revoked = true })
		ben.want(502, "GET", todoAPI+"/lists", nil, nil)
		ben.want(409, "GET", todoAPI+"/lists", nil, nil)
		if st := status(ben); st.Account == nil || st.Account.Problem != "sign_in" {
			t.Fatalf("status: %+v", st.Account)
		}
		ben.want(409, "POST", todoAPI+"/links", obj{"listId": create(ben, lists, obj{"name": "Later"})}, nil)
		// The same account signs in again and keeps its link.
		ms.Lock(func() { ms.Revoked = false })
		if to := connectTodo(t, ben, "good"); to != "/household/microsoft-todo?connected=1" {
			t.Fatalf("connect: %q", to)
		}
		if st := status(ben); st.Account.Problem != "" || len(st.Items) != 1 {
			t.Fatalf("status after a new sign-in: %+v %+v", st.Account, st.Items)
		}
		look(ben, link.ID)
	})

	t.Run("another account", func(t *testing.T) {
		ms.Lock(func() { ms.Account, ms.Subject = "other@example.com", "subject-2" })
		if to := connectTodo(t, ben, "good"); to != "/household/microsoft-todo?connected=1" {
			t.Fatalf("connect: %q", to)
		}
		// The links were of the lists of the old account.
		st := status(ben)
		if st.Account.Name != "other@example.com" || len(st.Items) != 0 {
			t.Fatalf("status: %+v %+v", st.Account, st.Items)
		}
		ben.want(404, "POST", todoAPI+"/links/"+link.ID+"/sync", nil, nil)
	})

	t.Run("take the account away", func(t *testing.T) {
		ben.want(201, "POST", todoAPI+"/links", obj{"listId": groceries, "todoListId": shop}, &link)
		look(ben, link.ID)
		before := len(ms.Subscriptions())
		ben.want(204, "DELETE", todoAPI+"/account", nil, nil)
		if st := status(ben); st.Account != nil || len(st.Items) != 0 {
			t.Fatalf("status: %+v", st)
		}
		ben.want(404, "DELETE", todoAPI+"/account", nil, nil)
		// The two lists keep their items, and the subscription ends.
		if got := texts(get(ben, groceries)); got != "3 paper towels, bread, pepper, salt" {
			t.Errorf("Mealie has %q", got)
		}
		deadline := time.Now().Add(10 * time.Second)
		for len(ms.Subscriptions()) >= before {
			if time.Now().After(deadline) {
				t.Fatalf("the subscription did not end: %+v", ms.Subscriptions())
			}
			time.Sleep(20 * time.Millisecond)
		}
	})
}

// itemWords gives an item as the app shows it: "2 cups milk".
func itemWords(it shopItem) string {
	var words []string
	if it.Quantity != 0 {
		words = append(words, fmt.Sprint(math.Round(it.Quantity*1000)/1000))
	}
	if it.Unit != nil {
		name := it.Unit.Name
		if it.Quantity > 1 {
			name += "s"
		}
		words = append(words, name)
	}
	if it.Food != nil {
		name := it.Food.Name
		if it.Quantity > 1 && name == "egg" {
			name = "eggs"
		}
		words = append(words, name)
	}
	if it.Note != "" {
		words = append(words, it.Note)
	}
	return strings.Join(words, " ")
}

// TestMicrosoftTodoWorker has the worker bring the changes over, without
// a person who asks for a look.
func TestMicrosoftTodoWorker(t *testing.T) {
	ms := mstodotest.New(t)
	e := newEnvConfig(t, envConfig{microsoft: ms, todoPush: true, todoWorker: true})
	ben, _ := e.setup(t, "ben")
	var list shopList
	ben.want(201, "POST", "/api/v1/shopping-lists", obj{"name": "Groceries"}, &list)
	ben.want(200, "POST", "/api/v1/shopping-lists/"+list.ID+"/items", obj{"items": []obj{{"note": "bread"}}}, nil)
	if to := connectTodo(t, ben, "good"); to != "/household/microsoft-todo?connected=1" {
		t.Fatalf("connect: %q", to)
	}
	var link todoLink
	ben.want(201, "POST", todoAPI+"/links", obj{"listId": list.ID}, &link)
	shop := link.TodoListID

	wait := func(what string, ok func() bool) {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for !ok() {
			if time.Now().After(deadline) {
				t.Fatalf("%s: Mealie has %q, Microsoft To Do has %q", what, mealieText(t, ben, list.ID), ms.Text(shop))
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
	// The first look starts with the link.
	wait("the first look", func() bool { return ms.Text(shop) == "bread" })
	wait("a subscription", func() bool { return len(ms.Subscriptions()) == 1 })

	// A change in Mealie goes over without a wait for the next look.
	ben.want(200, "POST", "/api/v1/shopping-lists/"+list.ID+"/items", obj{"items": []obj{{"note": "soap"}}}, nil)
	wait("an item of Mealie", func() bool { return ms.Text(shop) == "bread, soap" })

	// Microsoft says that a task changed.
	ms.Add(shop, "candles")
	ms.SetDone(shop, ms.TaskID(shop, "bread"), true)
	if codes := ms.Notify(shop); len(codes) != 1 || codes[0] != 202 {
		t.Fatalf("a message of Microsoft: %v", codes)
	}
	wait("a task of Microsoft To Do", func() bool { return mealieText(t, ben, list.ID) == "[x] bread, candles, soap" })

	// The lists settle: the worker does not write the same change again
	// and again.
	time.Sleep(4 * time.Second)
	calls := ms.Calls()
	time.Sleep(3 * time.Second)
	if got := ms.Calls(); got != calls {
		t.Errorf("the worker asked Microsoft %d times while nothing changed", got-calls)
	}
	if got := ms.Text(shop); got != "[x] bread, candles, soap" {
		t.Errorf("Microsoft To Do has %q", got)
	}

	// A message without the secret of the subscription starts no look.
	sub := ms.Subscriptions()[0]
	res, err := http.Post(sub.NotifyURL, "application/json", strings.NewReader(`{"value":[{"subscriptionId":"`+sub.ID+`","clientState":"`+strings.Repeat("0", len(sub.ClientState))+`"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	time.Sleep(3 * time.Second)
	if got := ms.Calls(); got != calls {
		t.Errorf("a message with a wrong secret made the server ask Microsoft %d times", got-calls)
	}
	// One with the secret does.
	ms.Notify(shop)
	wait("a look after a message", func() bool { return ms.Calls() > calls })
}

func mealieText(t *testing.T, c *client, listID string) string {
	t.Helper()
	var l shopList
	c.want(200, "GET", "/api/v1/shopping-lists/"+listID, nil, &l)
	var parts []string
	for _, it := range l.Items {
		text := itemWords(it)
		if it.Checked {
			text = "[x] " + text
		}
		parts = append(parts, text)
	}
	slices.Sort(parts)
	return strings.Join(parts, ", ")
}

// TestMicrosoftTodoOff is a server without an app registration.
func TestMicrosoftTodoOff(t *testing.T) {
	e := newEnv(t, false)
	ben, _ := e.setup(t, "ben")
	var st todoStatus
	ben.want(200, "GET", todoAPI, nil, &st)
	if st.Enabled || st.Account != nil || len(st.Items) != 0 {
		t.Fatalf("status: %+v", st)
	}
	ben.want(409, "GET", todoAPI+"/lists", nil, nil)
	ben.want(409, "DELETE", todoAPI+"/account", nil, nil)
	if code, _ := ben.visit(todoAPI + "/connect"); code != 409 {
		t.Errorf("connect: status %d", code)
	}
	if code, to := ben.visit(mstodo.CallbackPath + "?code=good&state=x"); code != 302 || to != "/household/microsoft-todo?error=session" {
		t.Errorf("callback: %d %q", code, to)
	}
	res, err := http.Post(e.url+mstodo.NotifyPath, "application/json", strings.NewReader(`{"value":[{"subscriptionId":"x","clientState":"y"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 202 {
		t.Errorf("a message: status %d", res.StatusCode)
	}
}
