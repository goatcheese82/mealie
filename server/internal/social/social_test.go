package social

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/goatcheese82/mealie/server/internal/recipes"
)

func TestValidRating(t *testing.T) {
	for _, r := range []float64{0.5, 1, 1.5, 3, 4.5, 5} {
		if !ValidRating(r) {
			t.Errorf("%v is not valid", r)
		}
	}
	for _, r := range []float64{-1, 0, 0.25, 0.49, 3.3, 4.75, 5.5, 10} {
		if ValidRating(r) {
			t.Errorf("%v is valid", r)
		}
	}
}

func TestText(t *testing.T) {
	got, err := text("  one\r\ntwo \n", 20)
	if err != nil || got != "one\ntwo" {
		t.Errorf("got %q, %v", got, err)
	}
	// The limit is in characters, not in bytes.
	if _, err := text(strings.Repeat("é", 20), 20); err != nil {
		t.Errorf("20 characters: %v", err)
	}
	if _, err := text(strings.Repeat("é", 21), 20); !errors.Is(err, ErrTooLong) {
		t.Errorf("21 characters: %v", err)
	}
	// Spaces at the ends do not count.
	if _, err := text("  "+strings.Repeat("x", 20)+"  ", 20); err != nil {
		t.Errorf("20 characters with spaces: %v", err)
	}
}

func TestEventInputClean(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		kind string
		in   EventInput
		want error
	}{
		{"made, nothing more", KindMade, EventInput{}, nil},
		{"made for dinner", KindMade, EventInput{Meal: "dinner", Message: " Good. "}, nil},
		{"made for an unknown meal", KindMade, EventInput{Meal: "brunch"}, ErrBadMeal},
		{"note", KindNote, EventInput{Message: "Hot oven."}, nil},
		{"note without text", KindNote, EventInput{Message: " \n "}, ErrNoText},
		{"note with a meal", KindNote, EventInput{Message: "x", Meal: "dinner"}, ErrBadMeal},
		{"created", KindCreated, EventInput{}, ErrBadKind},
		{"no kind", "", EventInput{}, ErrBadKind},
		{"long text", KindMade, EventInput{Message: strings.Repeat("x", MaxMessage+1)}, ErrTooLong},
		{"the longest text", KindMade, EventInput{Message: strings.Repeat("x", MaxMessage)}, nil},
		{"some hours from now", KindMade, EventInput{HappenedAt: now.Add(23 * time.Hour)}, nil},
		{"two days from now", KindMade, EventInput{HappenedAt: now.Add(48 * time.Hour)}, ErrBadTime},
		{"years ago", KindMade, EventInput{HappenedAt: now.AddDate(-30, 0, 0)}, nil},
		{"centuries ago", KindMade, EventInput{HappenedAt: now.AddDate(-300, 0, 0)}, ErrBadTime},
	}
	for _, tt := range tests {
		in := tt.in
		if err := in.clean(tt.kind, now); !errors.Is(err, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, err, tt.want)
			continue
		}
		if tt.want != nil {
			continue
		}
		if tt.in.HappenedAt.IsZero() && !in.HappenedAt.Equal(now) {
			t.Errorf("%s: the time is %s, want now", tt.name, in.HappenedAt)
		}
		if in.Message != strings.TrimSpace(tt.in.Message) {
			t.Errorf("%s: the text is %q", tt.name, in.Message)
		}
	}
}

func TestEventCanEdit(t *testing.T) {
	// The zero actor and the zero entry have the same household.
	if !(Event{Kind: KindMade}).CanEdit(recipes.Actor{}) {
		t.Error("a member cannot change an entry of the household")
	}
	if (Event{Kind: KindCreated}).CanEdit(recipes.Actor{Admin: true}) {
		t.Error("an admin can change a created entry")
	}
}
