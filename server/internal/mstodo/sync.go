package mstodo

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/shopping"
)

// The rules of a look are the rules of link.py of the Home Assistant
// integration, which keeps a shopping list and a to-do list of Home
// Assistant the same. Microsoft Graph says more than Home Assistant does:
// it gives the id of a new task at once, it shows the tasks that are
// ticked off, and it says when a task is deleted. So this link does not
// wait to see whether a task is gone.

const (
	// maxErrors: one item that a list refuses must not stop the others.
	// After more errors than this, the list itself has a problem.
	maxErrors = 3
	// maxPasses: a change on one side can cause a change on the other, so
	// a look goes over the items again.
	maxPasses = 4
)

// pair is an item and a task that belong together, as the two were after
// the last look.
type pair struct {
	TaskID string `json:"task_id"`
	// ItemID is nil for a task that became one with another item of the
	// shopping list. The link then takes the task off the other list.
	ItemID   *uuid.UUID `json:"item_id"`
	ItemText string     `json:"item_text"`
	TaskText string     `json:"task_text"`
	Done     bool       `json:"done"`
}

// todo is the list of Microsoft To Do of a link.
type todo interface {
	// get returns a task of which an answer with changes had only a part.
	get(ctx context.Context, id string) (Task, error)
	add(ctx context.Context, title string) (Task, error)
	rename(ctx context.Context, id, title string) (Task, error)
	setDone(ctx context.Context, id string, done bool) error
	remove(ctx context.Context, id string) error
}

// local is the shopping list of a link. Each change answers with the list
// as it is then.
type local interface {
	list(ctx context.Context) (shopping.List, error)
	// read gives the item for each text, as the app reads a line that a
	// person types.
	read(ctx context.Context, texts []string) ([]shopping.ItemInput, error)
	add(ctx context.Context, in shopping.ItemInput) (shopping.List, error)
	// change gives an item what in has. The item keeps its label, its
	// recipes and its check.
	change(ctx context.Context, item shopping.Item, in shopping.ItemInput) (shopping.List, error)
	check(ctx context.Context, itemID uuid.UUID, checked bool) (shopping.List, error)
}

// look is one look at a link: it brings the changes of each list to the
// other one.
type look struct {
	todo  todo
	local local
	pairs []*pair

	list  shopping.List
	items map[uuid.UUID]shopping.Item
	// tasks are the tasks that the link knows: the tasks of the pairs as
	// they were, with the changes after the last look. gone are the tasks
	// that are no longer on the list.
	tasks map[string]Task
	gone  map[string]bool
	// order has the ids of the changed tasks in the order of the answer.
	order []string
	errs  []error
}

// errStop ends a look that had too many errors.
var errStop = errors.New("mstodo: too many errors in one look")

// run does the look. ch are the changes of the tasks after the last look.
// The pairs are right after it also when it returns an error: the next
// look then tries the rest again.
func (l *look) run(ctx context.Context, ch changes) error {
	list, err := l.local.list(ctx)
	if err != nil {
		return err
	}
	l.take(list)
	if err := l.apply(ctx, ch); err != nil {
		return err
	}
	for range maxPasses {
		changed, err := l.pass(ctx)
		if err != nil {
			return err
		}
		if !changed {
			break
		}
	}
	return nil
}

func (l *look) take(list shopping.List) {
	l.list = list
	l.items = make(map[uuid.UUID]shopping.Item, len(list.Items))
	for _, it := range list.Items {
		l.items[it.ID] = it
	}
}

// apply puts the changes on what the link knows of the tasks.
func (l *look) apply(ctx context.Context, ch changes) error {
	l.tasks, l.gone = map[string]Task{}, map[string]bool{}
	for _, p := range l.pairs {
		l.tasks[p.TaskID] = Task{ID: p.TaskID, Title: p.TaskText, Done: p.Done}
	}
	seen := map[string]bool{}
	for _, c := range ch.Tasks {
		task, known := l.tasks[c.ID]
		if !known && (c.Title == nil || c.Done == nil) {
			// A new task of which the answer has only a part.
			full, err := l.todo.get(ctx, c.ID)
			if notFound(err) {
				continue
			}
			if err != nil {
				return err
			}
			task = full
		}
		task.ID = c.ID
		if c.Title != nil {
			task.Title = *c.Title
		}
		if c.Done != nil {
			task.Done = *c.Done
		}
		l.tasks[c.ID] = task
		if !seen[c.ID] {
			seen[c.ID] = true
			l.order = append(l.order, c.ID)
		}
	}
	for _, id := range ch.Removed {
		l.gone[id] = true
	}
	if ch.Full {
		// The answer has every task of the list.
		for _, p := range l.pairs {
			if !seen[p.TaskID] {
				l.gone[p.TaskID] = true
			}
		}
	}
	return nil
}

// pass looks at each item one time. changed is true when something changed.
func (l *look) pass(ctx context.Context) (changed bool, err error) {
	l.errs = nil
	try := func(did bool, err error) error {
		if err != nil {
			if ctx.Err() != nil {
				return err
			}
			l.errs = append(l.errs, err)
			if len(l.errs) >= maxErrors {
				return errors.Join(errStop, l.errs[0])
			}
			return nil
		}
		changed = changed || did
		return nil
	}
	for _, p := range slices.Clone(l.pairs) {
		if err := try(l.settle(ctx, p)); err != nil {
			return changed, err
		}
	}
	if err := try(false, l.match(ctx)); err != nil {
		return changed, err
	}
	for _, it := range l.newItems() {
		if err := try(l.addTask(ctx, it)); err != nil {
			return changed, err
		}
	}
	for _, t := range l.newTasks() {
		if err := try(l.addItem(ctx, t)); err != nil {
			return changed, err
		}
	}
	if len(l.errs) > 0 {
		return changed, l.errs[0]
	}
	return changed, nil
}

func (l *look) drop(p *pair) {
	l.pairs = slices.DeleteFunc(l.pairs, func(x *pair) bool { return x == p })
}

func (l *look) paired() (items map[uuid.UUID]bool, tasks map[string]bool) {
	items, tasks = map[uuid.UUID]bool{}, map[string]bool{}
	for _, p := range l.pairs {
		tasks[p.TaskID] = true
		if p.ItemID != nil {
			items[*p.ItemID] = true
		}
	}
	return items, tasks
}

// newItems are the items that are not checked and have no task.
func (l *look) newItems() []shopping.Item {
	known, _ := l.paired()
	var out []shopping.Item
	for _, it := range l.list.Items {
		if !it.Checked && !known[it.ID] {
			out = append(out, it)
		}
	}
	return out
}

// newTasks are the tasks that are not ticked off and have no item.
func (l *look) newTasks() []Task {
	_, known := l.paired()
	var out []Task
	for _, id := range l.order {
		t := l.tasks[id]
		if !t.Done && !known[id] && !l.gone[id] && strings.TrimSpace(t.Title) != "" {
			out = append(out, t)
		}
	}
	return out
}

// settle brings a change of one of the two of a pair to the other.
func (l *look) settle(ctx context.Context, p *pair) (bool, error) {
	task, hasTask := l.tasks[p.TaskID]
	hasTask = hasTask && !l.gone[p.TaskID]
	var item *shopping.Item
	if p.ItemID != nil {
		if it, ok := l.items[*p.ItemID]; ok {
			item = &it
		}
	}
	switch {
	case item == nil:
		// The item is off the shopping list, or is one with another item
		// now. A task that a person gave a new text at the same time stays,
		// and comes back as a new item.
		if hasTask && !task.Done && (p.ItemID == nil || same(task.Title, p.TaskText)) {
			if err := l.todo.remove(ctx, task.ID); err != nil {
				return false, err
			}
			l.gone[task.ID] = true
		} else if hasTask && !slices.Contains(l.order, task.ID) {
			l.order = append(l.order, task.ID)
		}
		l.drop(p)
		return true, nil
	case !hasTask:
		// A person deleted or moved the task. The link never deletes an
		// item of the shopping list: it checks the item.
		if !item.Checked && !p.Done {
			if err := l.check(ctx, item.ID, true); err != nil {
				return false, err
			}
		}
		// An item that is open again in Mealie gets a new task.
		l.drop(p)
		return true, nil
	}

	changed := false
	if item.Checked != task.Done {
		if item.Checked != p.Done {
			if err := l.todo.setDone(ctx, task.ID, item.Checked); err != nil {
				return false, err
			}
			task.Done = item.Checked
			l.tasks[task.ID] = task
		} else if err := l.check(ctx, item.ID, task.Done); err != nil {
			return false, err
		}
		changed = true
	}
	p.Done = task.Done
	if changed || p.Done {
		return changed, nil
	}
	return l.settleText(ctx, p, *item, task)
}

func (l *look) check(ctx context.Context, itemID uuid.UUID, checked bool) error {
	list, err := l.local.check(ctx, itemID, checked)
	if err != nil {
		return err
	}
	l.take(list)
	return nil
}

// settleText brings a new text to the other side. A text that changed on
// both sides comes from Mealie. The pair gets the new texts only after
// the change: when the change fails, the next look tries it again.
func (l *look) settleText(ctx context.Context, p *pair, item shopping.Item, task Task) (bool, error) {
	text := item.Text()
	title := short(text)
	if same(title, task.Title) {
		p.ItemText, p.TaskText = text, task.Title
		return false, nil
	}
	if title != "" && (text != p.ItemText || strings.TrimSpace(task.Title) == "") {
		now, err := l.todo.rename(ctx, task.ID, title)
		if err != nil {
			return false, err
		}
		// Microsoft can write the text in its own way.
		p.ItemText, p.TaskText = text, now.Title
		l.tasks[task.ID] = Task{ID: task.ID, Title: now.Title, Done: task.Done}
		return true, nil
	}
	if same(task.Title, p.TaskText) {
		return false, nil
	}
	read, err := l.local.read(ctx, []string{task.Title})
	if err != nil {
		return false, err
	}
	list, err := l.local.change(ctx, item, read[0])
	if err != nil {
		return false, err
	}
	l.take(list)
	p.TaskText = task.Title
	if now, ok := l.items[item.ID]; ok {
		p.ItemText = now.Text()
	}
	return true, nil
}

// match makes pairs of the new items and the new tasks that are the same
// thing, so that a first look does not write each item two times.
func (l *look) match(ctx context.Context) error {
	items, tasks := l.newItems(), l.newTasks()
	if len(items) == 0 || len(tasks) == 0 {
		return nil
	}
	titles := make([]string, len(tasks))
	for i, t := range tasks {
		titles[i] = t.Title
	}
	read, err := l.local.read(ctx, titles)
	if err != nil {
		return err
	}
	for i, t := range tasks {
		for j, it := range items {
			if foldText(it.Text()) == foldText(t.Title) || isItem(it, read[i]) {
				l.pairs = append(l.pairs, &pair{TaskID: t.ID, ItemID: &it.ID, ItemText: it.Text(), TaskText: t.Title})
				items = slices.Delete(items, j, j+1)
				break
			}
		}
	}
	return nil
}

// addTask puts an item of Mealie on the list of Microsoft To Do.
func (l *look) addTask(ctx context.Context, it shopping.Item) (bool, error) {
	text := it.Text()
	title := short(text)
	if title == "" {
		return false, nil
	}
	task, err := l.todo.add(ctx, title)
	if err != nil {
		return false, err
	}
	l.tasks[task.ID] = task
	l.pairs = append(l.pairs, &pair{TaskID: task.ID, ItemID: &it.ID, ItemText: text, TaskText: task.Title})
	return true, nil
}

// addItem puts a task of Microsoft To Do on the shopping list.
func (l *look) addItem(ctx context.Context, t Task) (bool, error) {
	read, err := l.local.read(ctx, []string{t.Title})
	if err != nil {
		return false, err
	}
	before := l.items
	list, err := l.local.add(ctx, read[0])
	if err != nil {
		return false, err
	}
	l.take(list)
	p := &pair{TaskID: t.ID, TaskText: t.Title}
	// Another person can add an item at the same time, so it must be the same.
	for _, it := range list.Items {
		if _, old := before[it.ID]; !old && isItem(it, read[0]) {
			p.ItemID, p.ItemText = &it.ID, it.Text()
			break
		}
	}
	// Without an item, the task became one with an item of the shopping
	// list. The other list has that item already, or gets it as a new one,
	// and the next pass takes this task off.
	l.pairs = append(l.pairs, p)
	return true, nil
}
