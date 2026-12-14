package planner

import (
	"testing"
	"time"
)

func TestInsertAt(t *testing.T) {
	cases := []struct {
		name string
		list []EntryType
		add  EntryType
		want int
	}{
		{"an empty list", nil, Dinner, 0},
		{"after the last entry of its type", []EntryType{Breakfast, Dinner, Dinner, Dessert}, Dinner, 3},
		{"before the first later type", []EntryType{Breakfast, Dinner}, Lunch, 1},
		{"at the end when no type is later", []EntryType{Breakfast, Lunch}, Dessert, 2},
		{"at the start when every type is later", []EntryType{Lunch, Dinner}, Breakfast, 0},
		// A person put dinner before breakfast. A second dinner stays with the first.
		{"a list in the order of a person", []EntryType{Dinner, Breakfast}, Dinner, 1},
		{"a list in the order of a person, new type", []EntryType{Dinner, Breakfast}, Lunch, 0},
		{"an unknown type is last", []EntryType{Breakfast, "brunch"}, Dessert, 1},
	}
	for _, c := range cases {
		if got := insertAt(c.list, c.add); got != c.want {
			t.Errorf("%s: insertAt = %d, want %d", c.name, got, c.want)
		}
	}
}

func TestEntryInputClean(t *testing.T) {
	in := EntryInput{Day: time.Date(2026, 12, 14, 18, 30, 0, 0, time.FixedZone("x", -5*3600)), Title: "  Leftovers ", Note: " cold "}
	if err := in.clean(); err != nil {
		t.Fatal(err)
	}
	if in.Title != "Leftovers" || in.Note != "cold" || in.Scale != 1 {
		t.Errorf("clean: %+v", in)
	}
	if !in.Day.Equal(Day(2026, 12, 14)) {
		t.Errorf("day = %s", in.Day)
	}
	empty := EntryInput{Day: Day(2026, 12, 14), Title: "  "}
	if err := empty.clean(); err != ErrNoContent {
		t.Errorf("an entry with no recipe and no title: %v", err)
	}
}

func TestEndDay(t *testing.T) {
	day := Day(2026, 12, 28)
	if endDay(day, false) != nil {
		t.Error("a day entry has an end day")
	}
	if end := endDay(day, true); end == nil || !end.Equal(Day(2027, 1, 3)) {
		t.Errorf("end day = %v", end)
	}
}

func TestWeekdays(t *testing.T) {
	// 2026-12-14 is a Monday.
	if got := Weekdays[Day(2026, 12, 14).Weekday()]; got != "monday" {
		t.Errorf("weekday = %s", got)
	}
}
