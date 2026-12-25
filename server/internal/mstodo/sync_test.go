package mstodo

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/shopping"
)

// fakeTodo is a list of Microsoft To Do in memory. It remembers what
// changed after the last look, as the changes of Microsoft Graph do.
type fakeTodo struct {
	tasks   []Task
	changed []string
	removed []string
	n       int
	// writes counts the changes that the link made.
	writes int
	// failAdd makes add fail for a title.
	failAdd string
}

func (f *fakeTodo) index(id string) int {
	return slices.IndexFunc(f.tasks, func(t Task) bool { return t.ID == id })
}

// person makes a change as a person does in Microsoft To Do.
func (f *fakeTodo) personAdds(title string, done bool) string {
	f.n++
	id := "t" + strconv.Itoa(f.n)
	f.tasks = append(f.tasks, Task{ID: id, Title: title, Done: done})
	f.changed = append(f.changed, id)
	return id
}

func (f *fakeTodo) personRenames(id, title string) {
	f.tasks[f.index(id)].Title = title
	f.changed = append(f.changed, id)
}

func (f *fakeTodo) personSetsDone(id string, done bool) {
	f.tasks[f.index(id)].Done = done
	f.changed = append(f.changed, id)
}

func (f *fakeTodo) personDeletes(id string) {
	f.tasks = slices.Delete(f.tasks, f.index(id), f.index(id)+1)
	f.removed = append(f.removed, id)
}

func (f *fakeTodo) id(title string) string {
	for _, t := range f.tasks {
		if t.Title == title {
			return t.ID
		}
	}
	return ""
}

// take returns the changes after the last look.
func (f *fakeTodo) take() changes {
	var ch changes
	for _, id := range f.changed {
		if i := f.index(id); i >= 0 {
			t := f.tasks[i]
			ch.Tasks = append(ch.Tasks, change{ID: id, Title: &t.Title, Done: &t.Done})
		}
	}
	ch.Removed = f.removed
	f.changed, f.removed = nil, nil
	return ch
}

func (f *fakeTodo) text() string {
	parts := make([]string, len(f.tasks))
	for i, t := range f.tasks {
		parts[i] = t.Title
		if t.Done {
			parts[i] = "[x] " + t.Title
		}
	}
	slices.Sort(parts)
	return strings.Join(parts, ", ")
}

func (f *fakeTodo) get(_ context.Context, id string) (Task, error) {
	if i := f.index(id); i >= 0 {
		return f.tasks[i], nil
	}
	return Task{}, &GraphError{Status: http.StatusNotFound}
}

func (f *fakeTodo) add(_ context.Context, title string) (Task, error) {
	if f.failAdd != "" && title == f.failAdd {
		return Task{}, &GraphError{Status: 503, Code: "serviceNotAvailable"}
	}
	f.writes++
	id := f.personAdds(title, false)
	return f.tasks[f.index(id)], nil
}

func (f *fakeTodo) rename(_ context.Context, id, title string) (Task, error) {
	f.writes++
	f.personRenames(id, title)
	return f.tasks[f.index(id)], nil
}

func (f *fakeTodo) setDone(_ context.Context, id string, done bool) error {
	f.writes++
	f.personSetsDone(id, done)
	return nil
}

func (f *fakeTodo) remove(_ context.Context, id string) error {
	f.writes++
	f.personDeletes(id)
	return nil
}

// fakeLocal is a shopping list in memory. Its items have a quantity and a
// note, and two open items with the same note become one item.
type fakeLocal struct {
	items  []shopping.Item
	writes int
	clock  time.Time
}

func (f *fakeLocal) index(id uuid.UUID) int {
	return slices.IndexFunc(f.items, func(it shopping.Item) bool { return it.ID == id })
}

func (f *fakeLocal) id(note string) uuid.UUID {
	for _, it := range f.items {
		if it.Note == note {
			return it.ID
		}
	}
	return uuid.Nil
}

// settle makes the item at i one with another open item that has its note.
func (f *fakeLocal) settle(i int) {
	it := f.items[i]
	if it.Checked {
		return
	}
	for j, other := range f.items {
		if j != i && !other.Checked && foldText(other.Note) == foldText(it.Note) {
			f.items[j].Quantity += it.Quantity
			f.items = slices.Delete(f.items, i, i+1)
			return
		}
	}
}

func (f *fakeLocal) personAdds(text string, checked bool) uuid.UUID {
	in, _ := f.read(context.Background(), []string{text})
	it := shopping.Item{ID: uuid.Must(uuid.NewV7()), Quantity: in[0].Quantity, Note: in[0].Note, Checked: checked}
	f.items = append(f.items, it)
	f.settle(len(f.items) - 1)
	return it.ID
}

func (f *fakeLocal) text() string {
	parts := make([]string, len(f.items))
	for i, it := range f.items {
		parts[i] = it.Text()
		if it.Checked {
			parts[i] = "[x] " + it.Text()
		}
	}
	slices.Sort(parts)
	return strings.Join(parts, ", ")
}

func (f *fakeLocal) now() shopping.List {
	f.clock = f.clock.Add(time.Second)
	var l shopping.List
	l.UpdatedAt, l.Items = f.clock, slices.Clone(f.items)
	return l
}

func (f *fakeLocal) list(context.Context) (shopping.List, error) { return f.now(), nil }

// read knows a number at the start of a text: "2 eggs".
func (f *fakeLocal) read(_ context.Context, texts []string) ([]shopping.ItemInput, error) {
	out := make([]shopping.ItemInput, len(texts))
	for i, text := range texts {
		out[i] = shopping.ItemInput{Note: strings.TrimSpace(text)}
		if first, rest, ok := strings.Cut(out[i].Note, " "); ok {
			if n, err := strconv.Atoi(first); err == nil {
				out[i] = shopping.ItemInput{Quantity: float64(n), Note: rest}
			}
		}
	}
	return out, nil
}

func (f *fakeLocal) add(_ context.Context, in shopping.ItemInput) (shopping.List, error) {
	f.writes++
	f.items = append(f.items, shopping.Item{ID: uuid.Must(uuid.NewV7()), Quantity: in.Quantity, Note: in.Note})
	f.settle(len(f.items) - 1)
	return f.now(), nil
}

func (f *fakeLocal) change(_ context.Context, item shopping.Item, in shopping.ItemInput) (shopping.List, error) {
	f.writes++
	i := f.index(item.ID)
	f.items[i].Quantity, f.items[i].Note = in.Quantity, in.Note
	f.settle(i)
	return f.now(), nil
}

func (f *fakeLocal) check(_ context.Context, itemID uuid.UUID, checked bool) (shopping.List, error) {
	f.writes++
	i := f.index(itemID)
	f.items[i].Checked = checked
	f.settle(i)
	return f.now(), nil
}

// pairing is a link in memory.
type pairing struct {
	t     *testing.T
	todo  *fakeTodo
	local *fakeLocal
	pairs []*pair
}

func newPairing(t *testing.T) *pairing {
	return &pairing{t: t, todo: &fakeTodo{}, local: &fakeLocal{}}
}

// look does one look and returns its error.
func (p *pairing) look(ch changes) error {
	l := &look{todo: p.todo, local: p.local, pairs: p.pairs}
	err := l.run(context.Background(), ch)
	p.pairs = l.pairs
	return err
}

// sync looks until nothing changes, and fails when a look has an error
// or the two lists do not settle.
func (p *pairing) sync() {
	p.t.Helper()
	for range 5 {
		before := p.todo.writes + p.local.writes
		if err := p.look(p.todo.take()); err != nil {
			p.t.Fatalf("look: %v", err)
		}
		if p.todo.writes+p.local.writes == before {
			return
		}
	}
	p.t.Fatalf("the lists do not settle: Mealie %q, To Do %q", p.local.text(), p.todo.text())
}

func (p *pairing) want(local, todo string) {
	p.t.Helper()
	if got := p.local.text(); got != local {
		p.t.Errorf("Mealie has %q, want %q", got, local)
	}
	if got := p.todo.text(); got != todo {
		p.t.Errorf("To Do has %q, want %q", got, todo)
	}
}

func TestFirstLookPutsEachListOnTheOther(t *testing.T) {
	p := newPairing(t)
	p.local.personAdds("milk", false)
	p.local.personAdds("2 eggs", false)
	p.local.personAdds("bread", true)
	p.todo.personAdds("Milk", false)
	p.todo.personAdds("tea", false)
	p.todo.personAdds("old", true)
	p.sync()
	// The same item on the two lists stays one item. An item that is
	// checked and a task that is ticked off stay where they are.
	p.want("2 eggs, [x] bread, milk, tea", "2 eggs, Milk, [x] old, tea")
	if len(p.pairs) != 3 {
		t.Errorf("%d pairs, want 3", len(p.pairs))
	}

	// A look without a change writes nothing.
	todoWrites, localWrites := p.todo.writes, p.local.writes
	p.sync()
	if p.todo.writes != todoWrites || p.local.writes != localWrites {
		t.Errorf("a look without a change wrote: To Do %d, Mealie %d", p.todo.writes-todoWrites, p.local.writes-localWrites)
	}
}

func TestChecks(t *testing.T) {
	p := newPairing(t)
	milk := p.local.personAdds("milk", false)
	p.local.personAdds("tea", false)
	p.sync()

	// A check in Mealie ticks the task off.
	p.local.items[p.local.index(milk)].Checked = true
	p.sync()
	p.want("[x] milk, tea", "[x] milk, tea")

	// An open task opens the item again.
	p.todo.personSetsDone(p.todo.id("milk"), false)
	p.sync()
	p.want("milk, tea", "milk, tea")

	// A tick in Microsoft To Do checks the item.
	p.todo.personSetsDone(p.todo.id("tea"), true)
	p.sync()
	p.want("[x] tea, milk", "[x] tea, milk")

	// An item that is open again in Mealie opens the task.
	p.local.items[p.local.index(p.local.id("tea"))].Checked = false
	p.sync()
	p.want("milk, tea", "milk, tea")
}

func TestTexts(t *testing.T) {
	p := newPairing(t)
	milk := p.local.personAdds("milk", false)
	p.local.personAdds("tea", false)
	p.sync()

	p.local.items[p.local.index(milk)].Note = "oat milk"
	p.sync()
	p.want("oat milk, tea", "oat milk, tea")

	p.todo.personRenames(p.todo.id("tea"), "3 green tea")
	p.sync()
	p.want("3 green tea, oat milk", "3 green tea, oat milk")
	if it := p.local.items[p.local.index(p.local.id("green tea"))]; it.Quantity != 3 {
		t.Errorf("the new text was not read into its parts: %+v", it)
	}

	// A text that changed on the two sides comes from Mealie.
	p.local.items[p.local.index(milk)].Note = "soy milk"
	p.todo.personRenames(p.todo.id("oat milk"), "rice milk")
	p.sync()
	p.want("3 green tea, soy milk", "3 green tea, soy milk")

	// The text of an item that is ticked off stays.
	p.todo.personSetsDone(p.todo.id("soy milk"), true)
	p.sync()
	p.todo.personRenames(p.todo.id("soy milk"), "almond milk")
	p.sync()
	p.want("3 green tea, [x] soy milk", "3 green tea, [x] almond milk")
}

func TestALongTextIsCutForMicrosoft(t *testing.T) {
	p := newPairing(t)
	long := strings.Repeat("a", 300)
	p.local.personAdds(long, false)
	p.sync()
	if got := []rune(p.todo.tasks[0].Title); len(got) != maxTitle || got[maxTitle-1] != '…' {
		t.Fatalf("the title has %d characters and ends with %q", len(got), got[len(got)-1])
	}
	// The cut title does not come back as a new text of the item.
	if p.local.items[0].Note != long || p.local.writes != 0 {
		t.Errorf("the item changed: %d writes", p.local.writes)
	}
}

func TestRemovedItemsAndTasks(t *testing.T) {
	p := newPairing(t)
	milk := p.local.personAdds("milk", false)
	tea := p.local.personAdds("tea", false)
	p.local.personAdds("jam", false)
	p.local.personAdds("rice", false)
	p.sync()

	// An item that is removed in Mealie goes off the other list.
	p.local.items = slices.Delete(p.local.items, p.local.index(milk), p.local.index(milk)+1)
	p.sync()
	p.want("jam, rice, tea", "jam, rice, tea")

	// A task that is ticked off stays when its item is removed.
	p.todo.personSetsDone(p.todo.id("tea"), true)
	p.sync()
	p.local.items = slices.Delete(p.local.items, p.local.index(tea), p.local.index(tea)+1)
	p.sync()
	p.want("jam, rice", "[x] tea, jam, rice")

	// A task that a person deletes checks the item. The link never
	// deletes an item of Mealie.
	p.todo.personDeletes(p.todo.id("jam"))
	p.sync()
	p.want("[x] jam, rice", "[x] tea, rice")

	// An item that is open again gets a new task.
	p.local.items[p.local.index(p.local.id("jam"))].Checked = false
	p.sync()
	p.want("jam, rice", "[x] tea, jam, rice")

	// A task with a new text stays when its item is removed at the same
	// time, and comes back as a new item.
	p.todo.personRenames(p.todo.id("rice"), "brown rice")
	p.local.items = slices.Delete(p.local.items, p.local.index(p.local.id("rice")), p.local.index(p.local.id("rice"))+1)
	p.sync()
	p.want("brown rice, jam", "[x] tea, brown rice, jam")
}

func TestATaskThatTheListHasAlready(t *testing.T) {
	p := newPairing(t)
	p.local.personAdds("2 eggs", false)
	p.sync()
	// Mealie adds the amounts, and the other list has the item one time.
	p.todo.personAdds("4 eggs", false)
	p.sync()
	p.want("6 eggs", "6 eggs")
	if len(p.pairs) != 1 || len(p.local.items) != 1 {
		t.Errorf("%d pairs and %d items, want 1 and 1", len(p.pairs), len(p.local.items))
	}

	// A text that makes two items the same thing makes them one item.
	p.local.personAdds("jam", false)
	p.sync()
	p.todo.personRenames(p.todo.id("jam"), "3 eggs")
	p.sync()
	p.want("9 eggs", "9 eggs")
}

func TestAnErrorStopsOneItemOnly(t *testing.T) {
	p := newPairing(t)
	p.local.personAdds("milk", false)
	p.local.personAdds("tea", false)
	p.todo.failAdd = "milk"
	err := p.look(p.todo.take())
	var ge *GraphError
	if !errors.As(err, &ge) || ge.Status != 503 {
		t.Fatalf("look: %v, want the error of Microsoft", err)
	}
	p.want("milk, tea", "tea")

	// The next look does the rest, and writes nothing two times.
	p.todo.failAdd = ""
	p.sync()
	p.want("milk, tea", "milk, tea")
}

func TestTooManyErrorsEndTheLook(t *testing.T) {
	p := newPairing(t)
	for i := range 5 {
		p.local.personAdds(fmt.Sprint("item ", i), false)
	}
	failing := &failingTodo{fakeTodo: p.todo}
	l := &look{todo: failing, local: p.local}
	err := l.run(context.Background(), changes{})
	if !errors.Is(err, errStop) || failing.tries != maxErrors {
		t.Fatalf("look: %v after %d tries, want a stop after %d", err, failing.tries, maxErrors)
	}
}

type failingTodo struct {
	*fakeTodo
	tries int
}

func (f *failingTodo) add(context.Context, string) (Task, error) {
	f.tries++
	return Task{}, &GraphError{Status: 500}
}

func TestAllTasksOfAList(t *testing.T) {
	p := newPairing(t)
	p.local.personAdds("milk", false)
	p.local.personAdds("tea", false)
	p.sync()

	// Microsoft does not know the last look any more, and answers with
	// all tasks. A task that is not in the answer is gone.
	p.todo.personDeletes(p.todo.id("tea"))
	p.todo.take()
	ch := changes{Full: true}
	for _, task := range p.todo.tasks {
		ch.Tasks = append(ch.Tasks, change{ID: task.ID, Title: &task.Title, Done: &task.Done})
	}
	if err := p.look(ch); err != nil {
		t.Fatal(err)
	}
	p.want("[x] tea, milk", "milk")
	if len(p.pairs) != 1 {
		t.Errorf("%d pairs, want 1", len(p.pairs))
	}
}

func TestAChangeWithOnlyAPart(t *testing.T) {
	p := newPairing(t)
	p.local.personAdds("milk", false)
	p.sync()

	// The answer has only the new state of a task that the link knows.
	id := p.todo.id("milk")
	p.todo.personSetsDone(id, true)
	p.todo.take()
	done := true
	if err := p.look(changes{Tasks: []change{{ID: id, Done: &done}}}); err != nil {
		t.Fatal(err)
	}
	p.want("[x] milk", "[x] milk")

	// The link asks for a new task of which the answer has only the id.
	id = p.todo.personAdds("tea", false)
	p.todo.take()
	if err := p.look(changes{Tasks: []change{{ID: id}}}); err != nil {
		t.Fatal(err)
	}
	p.want("[x] milk, tea", "[x] milk, tea")

	// A task that is gone when the link asks is no task.
	if err := p.look(changes{Tasks: []change{{ID: "nothing"}}}); err != nil {
		t.Fatal(err)
	}
	p.want("[x] milk, tea", "[x] milk, tea")
}
