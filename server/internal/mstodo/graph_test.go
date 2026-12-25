package mstodo

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/goatcheese82/mealie/server/internal/mstodo/mstodotest"
)

func testGraph(f *mstodotest.Fake) *graph {
	return &graph{
		http: &http.Client{Timeout: 5 * time.Second}, authURL: f.URL, graphURL: f.GraphURL(), tenant: "common",
		clientID: "client", clientSecret: "secret", redirectURL: "https://mealie.test" + CallbackPath,
	}
}

func TestTokens(t *testing.T) {
	f := mstodotest.New(t)
	g := testGraph(f)
	ctx := context.Background()

	if _, err := g.exchange(ctx, "bad"); !errors.Is(err, ErrSignIn) {
		t.Fatalf("a bad code: %v, want ErrSignIn", err)
	}
	first, err := g.exchange(ctx, "good")
	if err != nil {
		t.Fatal(err)
	}
	if first.Name != "ben@example.com" || first.Subject != "subject-1" || first.Refresh == "" || time.Until(first.Expires) < 30*time.Minute {
		t.Fatalf("tokens of a sign-in: %+v", first)
	}
	second, err := g.refresh(ctx, first.Refresh)
	if err != nil || second.Access == first.Access || second.Refresh == first.Refresh {
		t.Fatalf("refresh: %+v, %v", second, err)
	}
	// Microsoft takes the old refresh token no more.
	if _, err := g.refresh(ctx, first.Refresh); !errors.Is(err, ErrSignIn) {
		t.Fatalf("an old refresh token: %v, want ErrSignIn", err)
	}

	// Another error is not a reason to sign in again.
	wrong := testGraph(f)
	wrong.clientSecret = "wrong"
	var ge *GraphError
	if _, err := wrong.refresh(ctx, second.Refresh); !errors.As(err, &ge) || ge.Status != 401 || ge.Code != "invalid_client" {
		t.Fatalf("a wrong secret: %v", err)
	}

	// No answer.
	down := testGraph(f)
	down.authURL = "http://127.0.0.1:1"
	if _, err := down.refresh(ctx, second.Refresh); !errors.Is(err, ErrUnreachable) {
		t.Fatalf("no answer: %v, want ErrUnreachable", err)
	}
}

func TestListsAndTasks(t *testing.T) {
	f := mstodotest.New(t)
	g := testGraph(f)
	ctx := context.Background()
	tok, err := g.exchange(ctx, "good")
	if err != nil {
		t.Fatal(err)
	}
	token := tok.Access

	made, err := g.createList(ctx, token, "Groceries")
	if err != nil || made.Name != "Groceries" || made.Default {
		t.Fatalf("createList: %+v, %v", made, err)
	}
	lists, err := g.lists(ctx, token)
	if err != nil || len(lists) != 2 || !lists[0].Default || lists[1].ID != made.ID {
		t.Fatalf("lists: %+v, %v", lists, err)
	}

	// The first look has all tasks, over more than one page.
	f.Lock(func() { f.PageSize = 2 })
	var ids []string
	for _, title := range []string{"milk", "tea", "jam", "rice", "eggs"} {
		ids = append(ids, f.Add(made.ID, title))
	}
	f.SetDone(made.ID, ids[1], true)
	ch, err := g.changes(ctx, token, made.ID, "")
	if err != nil || !ch.Full || len(ch.Tasks) != 5 || len(ch.Removed) != 0 || ch.Next == "" {
		t.Fatalf("the first changes: %+v, %v", ch, err)
	}
	for _, c := range ch.Tasks {
		if c.Title == nil || c.Done == nil || *c.Done != (c.ID == ids[1]) {
			t.Errorf("a task of the first changes: %+v", c)
		}
	}

	// The next look has only what changed.
	task, err := g.addTask(ctx, token, made.ID, " salt ", &resource{WebURL: "https://mealie.test/shopping/1", ApplicationName: "Mealie", DisplayName: "Mealie"})
	if err != nil || task.Title != "salt" || task.Done {
		t.Fatalf("addTask: %+v, %v", task, err)
	}
	title, done := "oat milk", true
	if got, err := g.updateTask(ctx, token, made.ID, ids[0], &title, nil); err != nil || got.Title != "oat milk" || got.Done {
		t.Fatalf("updateTask title: %+v, %v", got, err)
	}
	if got, err := g.updateTask(ctx, token, made.ID, ids[2], nil, &done); err != nil || !got.Done || got.Title != "jam" {
		t.Fatalf("updateTask done: %+v, %v", got, err)
	}
	if err := g.deleteTask(ctx, token, made.ID, ids[3]); err != nil {
		t.Fatal(err)
	}
	// A task that is gone already is no error.
	if err := g.deleteTask(ctx, token, made.ID, ids[3]); err != nil {
		t.Fatalf("delete a task two times: %v", err)
	}
	next, err := g.changes(ctx, token, made.ID, ch.Next)
	if err != nil || next.Full || len(next.Tasks) != 3 || len(next.Removed) != 1 || next.Removed[0] != ids[3] {
		t.Fatalf("the next changes: %+v, %v", next, err)
	}
	if tasks := f.Tasks(made.ID); tasks[len(tasks)-1].Linked != "https://mealie.test/shopping/1" {
		t.Errorf("the new task has no link to Mealie: %+v", tasks[len(tasks)-1])
	}
	none, err := g.changes(ctx, token, made.ID, next.Next)
	if err != nil || len(none.Tasks) != 0 || len(none.Removed) != 0 {
		t.Fatalf("changes without a change: %+v, %v", none, err)
	}

	// When Microsoft does not know the last look any more, all tasks come.
	f.ExpireDelta()
	again, err := g.changes(ctx, token, made.ID, none.Next)
	if err != nil || !again.Full || len(again.Tasks) != 5 {
		t.Fatalf("changes after an old state: %+v, %v", again, err)
	}

	if got, err := g.task(ctx, token, made.ID, task.ID); err != nil || got.Title != "salt" {
		t.Fatalf("task: %+v, %v", got, err)
	}
	if _, err := g.task(ctx, token, made.ID, "nothing"); !notFound(err) {
		t.Fatalf("a task that is not there: %v", err)
	}
	if _, err := g.changes(ctx, token, "nothing", ""); !notFound(err) {
		t.Fatalf("a list that is not there: %v", err)
	}

	// The token goes only to Microsoft Graph.
	if err := g.call(ctx, token, http.MethodGet, "https://example.com/v1.0/me", nil, nil); err == nil {
		t.Fatal("the token went to another address")
	}
	var ge *GraphError
	if _, err := g.lists(ctx, "wrong"); !errors.As(err, &ge) || ge.Status != 401 || ge.Message != "The stand-in says InvalidAuthenticationToken." {
		t.Fatalf("a wrong token: %v", err)
	}
}
