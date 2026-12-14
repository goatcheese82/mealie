package cookbooks

import (
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/filter"
)

func TestFreeSlug(t *testing.T) {
	for _, c := range []struct {
		taken []string
		want  string
	}{
		{nil, "quick"},
		{[]string{"quick-dinners"}, "quick"},
		{[]string{"quick"}, "quick-1"},
		{[]string{"quick", "quick-1", "quick-3"}, "quick-2"},
	} {
		if got := freeSlug("quick", c.taken); got != c.want {
			t.Errorf("freeSlug with %v = %q, want %q", c.taken, got, c.want)
		}
	}
}

func TestReorder(t *testing.T) {
	id := func(n byte) uuid.UUID { return uuid.UUID{15: n} }
	have := []uuid.UUID{id(1), id(2), id(3), id(4)}
	for _, c := range []struct {
		ids, want []uuid.UUID
	}{
		{nil, have},
		{[]uuid.UUID{id(4), id(3), id(2), id(1)}, []uuid.UUID{id(4), id(3), id(2), id(1)}},
		// The cookbooks that the order does not name stay after it, as they were.
		{[]uuid.UUID{id(3)}, []uuid.UUID{id(3), id(1), id(2), id(4)}},
		{[]uuid.UUID{id(4), id(2)}, []uuid.UUID{id(4), id(2), id(1), id(3)}},
	} {
		got, ok := reorder(have, c.ids)
		if !ok || !slices.Equal(got, c.want) {
			t.Errorf("reorder(%v) = %v, %v; want %v", c.ids, got, ok, c.want)
		}
	}
	if _, ok := reorder(have, []uuid.UUID{id(1), id(9)}); ok {
		t.Error("an id that the household does not have is ok")
	}
}

func TestInputClean(t *testing.T) {
	in := Input{Name: "  Quick dinners ", Description: " Fast. ", Filter: `  tags.slug = "quick" `}
	if err := in.clean(); err != nil {
		t.Fatal(err)
	}
	if in.Name != "Quick dinners" || in.Description != "Fast." || in.Filter != `tags.slug = "quick"` {
		t.Errorf("after clean: %+v", in)
	}
	// No filter is all recipes.
	if err := (&Input{Name: "All"}).clean(); err != nil {
		t.Errorf("no filter: %v", err)
	}
	if err := (&Input{Name: "  "}).clean(); !errors.Is(err, ErrNoName) {
		t.Errorf("no name: %v", err)
	}
	var bad *filter.Error
	if err := (&Input{Name: "Bad", Filter: "color = 3"}).clean(); !errors.As(err, &bad) {
		t.Errorf("a field that does not exist: %v", err)
	}
	if err := (&Input{Name: "Bad", Filter: "name ="}).clean(); !errors.As(err, &bad) {
		t.Errorf("a filter that is cut off: %v", err)
	}
}
