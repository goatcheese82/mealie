package mealieimport

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// The types in this file read the values of a Mealie database dump. Mealie
// writes the dump from SQLite or from PostgreSQL, and the two do not write
// the same JSON: an id has hyphens or not, a boolean can be 0 or 1, and a
// number can be text. Each type accepts all forms. JSON null gives the zero
// value.

func isNull(b []byte) bool { return bytes.Equal(bytes.TrimSpace(b), []byte("null")) }

// ID is a UUID. Valid is false for null and for empty text.
type ID struct {
	UUID  uuid.UUID
	Valid bool
}

// UnmarshalJSON reads an id with or without hyphens.
func (v *ID) UnmarshalJSON(b []byte) error {
	*v = ID{}
	if isNull(b) {
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return fmt.Errorf("id %s: not text", b)
	}
	if s = strings.TrimSpace(s); s == "" {
		return nil
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return fmt.Errorf("id %q: %w", s, err)
	}
	*v = ID{UUID: id, Valid: true}
	return nil
}

// Ptr returns the id, or nil when there is none.
func (v ID) Ptr() *uuid.UUID {
	if !v.Valid {
		return nil
	}
	id := v.UUID
	return &id
}

// Text is a string. Numbers and booleans become their text.
type Text string

// UnmarshalJSON reads text, a number or a boolean.
func (v *Text) UnmarshalJSON(b []byte) error {
	*v = ""
	if isNull(b) {
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		*v = Text(s)
		return nil
	}
	b = bytes.TrimSpace(b)
	if len(b) > 0 && (b[0] == '{' || b[0] == '[') {
		return fmt.Errorf("text %.40s: an object or a list", b)
	}
	*v = Text(b)
	return nil
}

// Bool is a boolean. Set is false for null, so a caller can use its own default.
type Bool struct {
	Value bool
	Set   bool
}

// UnmarshalJSON reads true, false, 0, 1 and their text forms.
func (v *Bool) UnmarshalJSON(b []byte) error {
	*v = Bool{}
	if isNull(b) {
		return nil
	}
	switch strings.ToLower(strings.Trim(string(bytes.TrimSpace(b)), `"`)) {
	case "true", "1", "t":
		*v = Bool{Value: true, Set: true}
	case "false", "0", "f":
		*v = Bool{Set: true}
	default:
		return fmt.Errorf("boolean %.40s: not true or false", b)
	}
	return nil
}

// Or returns the value, or def for null.
func (v Bool) Or(def bool) bool {
	if !v.Set {
		return def
	}
	return v.Value
}

// Number is a number. Set is false for null and for empty text.
type Number struct {
	Value float64
	Set   bool
}

// UnmarshalJSON reads a number or a number as text.
func (v *Number) UnmarshalJSON(b []byte) error {
	*v = Number{}
	if isNull(b) {
		return nil
	}
	s := strings.TrimSpace(strings.Trim(string(bytes.TrimSpace(b)), `"`))
	if s == "" {
		return nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f != f || f > 1e300 || f < -1e300 {
		return fmt.Errorf("number %.40s: not a number", b)
	}
	*v = Number{Value: f, Set: true}
	return nil
}

// Time is a moment. Mealie writes times without a zone; they are UTC.
type Time struct{ time.Time }

var timeLayouts = []string{
	time.RFC3339Nano,
	"2006-01-02T15:04:05.999999999",
	"2006-01-02 15:04:05.999999999Z07:00",
	"2006-01-02 15:04:05.999999999",
	"2006-01-02",
}

// UnmarshalJSON reads the ISO forms that Mealie writes.
func (v *Time) UnmarshalJSON(b []byte) error {
	*v = Time{}
	if isNull(b) {
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return fmt.Errorf("time %.40s: not text", b)
	}
	if s = strings.TrimSpace(s); s == "" {
		return nil
	}
	for _, layout := range timeLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			*v = Time{t.UTC()}
			return nil
		}
	}
	return fmt.Errorf("time %q: unknown form", s)
}

// first returns the first time that is set, or def.
func first(def time.Time, times ...Time) time.Time {
	for _, t := range times {
		if !t.IsZero() {
			return t.Time
		}
	}
	return def
}
