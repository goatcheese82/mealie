package filter

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

var testSchema = Schema{
	"name":         {Kind: Text, Column: "r.name"},
	"totalSeconds": {Kind: Number, Column: "r.total_seconds"},
	"locked":       {Kind: Bool, Column: "r.locked"},
	"createdAt":    {Kind: Time, Column: "r.created_at"},
	"ownerId":      {Kind: UUID, Column: "r.user_id"},
	"tags.id":      {Kind: UUID, Column: "t.id", Exists: "EXISTS (SELECT 1 FROM tags t WHERE t.r = r.id AND {cond})"},
	"tags.name":    {Kind: Text, Column: "t.name", Exists: "EXISTS (SELECT 1 FROM tags t WHERE t.r = r.id AND {cond})"},
}

var testNow = time.Date(2026, 3, 31, 12, 0, 0, 0, time.UTC)

func compile(t *testing.T, s string) Compiled {
	t.Helper()
	e, err := Parse(s)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	c, err := testSchema.Compile(e, 3, testNow, nil)
	if err != nil {
		t.Fatalf("compile %q: %v", s, err)
	}
	return c
}

func TestCompile(t *testing.T) {
	id1 := uuid.MustParse("0198f2f0-0000-7000-8000-000000000001")
	id2 := uuid.MustParse("0198f2f0-0000-7000-8000-000000000002")
	const tags = "EXISTS (SELECT 1 FROM tags t WHERE t.r = r.id AND "
	tests := []struct {
		in   string
		sql  string
		args []any
	}{
		{"", "TRUE", nil},
		{`name = "Soup"`, "(r.name = $3::text)", []any{"Soup"}},
		{`name = 'It\'s soup'`, "(r.name = $3::text)", []any{"It's soup"}},
		{`name = soup`, "(r.name = $3::text)", []any{"soup"}},
		{`name != "Soup"`, "(r.name IS DISTINCT FROM $3::text)", []any{"Soup"}},
		{`name <> "Soup"`, "(r.name IS DISTINCT FROM $3::text)", []any{"Soup"}},
		{`name like "%soup%"`, "(search_norm(r.name) LIKE search_norm($3))", []any{"%soup%"}},
		{`name NOT LIKE "%soup%"`, "(r.name IS NULL OR NOT search_norm(r.name) LIKE search_norm($3))", []any{"%soup%"}},
		{`totalSeconds <= 1800`, "(r.total_seconds <= $3::double precision)", []any{1800.0}},
		{`totalSeconds IS NULL`, "(r.total_seconds IS NULL)", nil},
		{`totalSeconds is not null`, "(r.total_seconds IS NOT NULL)", nil},
		{`totalSeconds IN [600, 1200]`, "(r.total_seconds = ANY($3::double precision[]))", []any{[]float64{600, 1200}}},
		{`name NOT IN ["a", b]`, "(r.name IS NULL OR r.name <> ALL($3::text[]))", []any{[]string{"a", "b"}}},
		{`locked = TRUE`, "(r.locked = $3::boolean)", []any{true}},
		{`createdAt >= 2026-01-15`, "(r.created_at >= $3::timestamptz)", []any{time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)}},
		{`createdAt >= 2026-01-15T08:30:00+02:00`, "(r.created_at >= $3::timestamptz)", []any{time.Date(2026, 1, 15, 6, 30, 0, 0, time.UTC)}},
		{`createdAt > $NOW-30d`, "(r.created_at > $3::timestamptz)", []any{time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)}},
		{`createdAt < $now`, "(r.created_at < $3::timestamptz)", []any{testNow}},
		{`ownerId = ` + id1.String(), "(r.user_id = $3::uuid)", []any{id1}},
		{`tags.id = ` + id1.String(), "(" + tags + "t.id = $3::uuid))", []any{id1}},
		{`tags.id != ` + id1.String(), "(NOT (" + tags + "t.id = $3::uuid)))", []any{id1}},
		{`tags.id IN [` + id1.String() + `, "` + id2.String() + `"]`, "(" + tags + "t.id = ANY($3::uuid[])))", []any{[]uuid.UUID{id1, id2}}},
		{`tags.id NOT IN [` + id1.String() + `]`, "(NOT (" + tags + "t.id = ANY($3::uuid[]))))", []any{[]uuid.UUID{id1}}},
		{
			`tags.id CONTAINS ALL [` + id1.String() + `, ` + id2.String() + `]`,
			"((" + tags + "t.id = $3::uuid)) AND (" + tags + "t.id = $4::uuid)))", []any{id1, id2},
		},
		{`tags.id IS NULL`, "(NOT (" + tags + "TRUE)))", nil},
		{`tags.id IS NOT NULL`, "(" + tags + "TRUE))", nil},
		{`tags.name LIKE "din%"`, "(" + tags + "search_norm(t.name) LIKE search_norm($3)))", []any{"din%"}},
		{`tags.name NOT LIKE "din%"`, "(NOT (" + tags + "search_norm(t.name) LIKE search_norm($3))))", []any{"din%"}},
		{
			`name = a AND name = b OR name = c`,
			"(((r.name = $3::text) AND (r.name = $4::text)) OR (r.name = $5::text))", []any{"a", "b", "c"},
		},
		{
			`name = a and (name = b or not name = c)`,
			"((r.name = $3::text) AND ((r.name = $4::text) OR (NOT (r.name = $5::text))))", []any{"a", "b", "c"},
		},
	}
	for _, tt := range tests {
		got := compile(t, tt.in)
		if got.SQL != tt.sql {
			t.Errorf("%s\n got  %s\n want %s", tt.in, got.SQL, tt.sql)
		}
		if !reflect.DeepEqual(got.Args, tt.args) {
			t.Errorf("%s\n got args  %#v\n want args %#v", tt.in, got.Args, tt.args)
		}
	}
}

func TestErrors(t *testing.T) {
	deep := strings.Repeat("(", MaxDepth+2) + "name = a" + strings.Repeat(")", MaxDepth+2)
	many := strings.TrimSuffix(strings.Repeat("name = a AND ", MaxConditions+1), " AND ")
	tests := []struct {
		in   string
		pos  int
		want string
	}{
		{`name`, 4, "expected an operator"},
		{`name =`, 6, "expected a value"},
		{`name = "soup`, 7, "no closing quote"},
		{`name == a`, 5, `use "="`},
		{`name = a b`, 9, "expected AND or OR"},
		{`name = a AND`, 12, "expected a field name"},
		{`(name = a`, 9, `expected ")"`},
		{`name IN a`, 8, `expected "["`},
		{`name IN [a b]`, 11, `expected "," or "]"`},
		{`name IN []`, 9, "expected a value"},
		{`name NOT a`, 9, "expected LIKE or IN"},
		{`name CONTAINS [a]`, 14, "expected ALL"},
		{`name IS a`, 8, "expected NULL"},
		{`1name = a`, 0, "expected a field name"},
		{`name = a; DROP TABLE recipes`, 8, "unexpected character"},
		{`nope = a`, 0, `unknown field "nope"`},
		{`totalSeconds = abc`, 15, "needs a number"},
		{`totalSeconds = "5"`, 15, "needs a number"},
		{`totalSeconds LIKE "5"`, 0, "LIKE needs a text field"},
		{`locked > true`, 0, "cannot be used with >"},
		{`locked = yes`, 9, "needs true or false"},
		{`ownerId = abc`, 10, "needs a UUID"},
		{`createdAt > yesterday`, 12, "needs a date"},
		{`createdAt > $NOW-3x`, 12, "needs a date"},
		{`name CONTAINS ALL [a]`, 0, "CONTAINS ALL needs a field with many values"},
		{`tags.id IN [abc]`, 12, "needs a UUID"},
		{deep, MaxDepth + 1, "nested more than"},
		{many, len("name = a AND ") * MaxConditions, "more than 50 conditions"},
		{strings.Repeat("a", MaxLength+1), MaxLength, "longer than"},
	}
	for _, tt := range tests {
		e, err := Parse(tt.in)
		if err == nil {
			_, err = testSchema.Compile(e, 1, testNow, nil)
		}
		var fe *Error
		if !errors.As(err, &fe) {
			t.Errorf("%.40s: got error %v, want a filter error", tt.in, err)
			continue
		}
		if fe.Pos != tt.pos || !strings.Contains(fe.Msg, tt.want) {
			t.Errorf("%.40s: got %q at %d, want %q at %d", tt.in, fe.Msg, fe.Pos, tt.want, tt.pos)
		}
	}
}

func TestNowOffsets(t *testing.T) {
	tests := map[string]time.Time{
		"$NOW":     testNow,
		"$NOW+90s": testNow.Add(90 * time.Second),
		"$NOW-15m": testNow.Add(-15 * time.Minute),
		"$NOW+2h":  testNow.Add(2 * time.Hour),
		"$NOW-2w":  testNow.AddDate(0, 0, -14),
		"$NOW-1M":  testNow.AddDate(0, -1, 0),
		"$NOW+1y":  testNow.AddDate(1, 0, 0),
	}
	for in, want := range tests {
		got, err := convert(Time, Value{Text: in}, testNow)
		if err != nil || !got.(time.Time).Equal(want) {
			t.Errorf("%s: got %v, %v, want %v", in, got, err, want)
		}
	}
	if _, err := convert(Time, Value{Text: "$NOW", Quoted: true}, testNow); err == nil {
		t.Error(`a quoted "$NOW" must not be a date`)
	}
}

func TestCompileVars(t *testing.T) {
	user := uuid.MustParse("0198f2f0-0000-7000-8000-000000000001")
	house := uuid.MustParse("0198f2f0-0000-7000-8000-000000000002")
	schema := Schema{
		"name":     {Kind: Text, Column: "r.name"},
		"favorite": {Kind: Bool, Column: "EXISTS (SELECT 1 FROM marks m WHERE m.r = r.id AND m.u = {user}::uuid)"},
		"mine":     {Kind: Number, Column: "(SELECT m.rating FROM marks m WHERE m.r = r.id AND m.u = {user}::uuid)"},
		"made.at":  {Kind: Time, Column: "e.at", Exists: "EXISTS (SELECT 1 FROM events e WHERE e.r = r.id AND e.h = {household}::uuid AND {cond})"},
	}
	vars := Vars{"user": user, "household": house}
	tests := []struct {
		in   string
		sql  string
		args []any
	}{
		// A field without a marker uses no value.
		{`name = "Soup"`, "(r.name = $2::text)", []any{"Soup"}},
		// The value comes before the argument of the comparison.
		{`favorite = true`, "(EXISTS (SELECT 1 FROM marks m WHERE m.r = r.id AND m.u = $2::uuid) = $3::boolean)", []any{user, true}},
		// One value has one placeholder, also for two fields.
		{
			`favorite = true AND mine >= 4`,
			"((EXISTS (SELECT 1 FROM marks m WHERE m.r = r.id AND m.u = $2::uuid) = $3::boolean) AND " +
				"((SELECT m.rating FROM marks m WHERE m.r = r.id AND m.u = $2::uuid) >= $4::double precision))",
			[]any{user, true, 4.0},
		},
		{`mine IS NULL`, "((SELECT m.rating FROM marks m WHERE m.r = r.id AND m.u = $2::uuid) IS NULL)", []any{user}},
		// A marker in Exists, next to {cond}.
		{
			`made.at IS NOT NULL AND favorite = false`,
			"((EXISTS (SELECT 1 FROM events e WHERE e.r = r.id AND e.h = $2::uuid AND TRUE)) AND " +
				"(EXISTS (SELECT 1 FROM marks m WHERE m.r = r.id AND m.u = $3::uuid) = $4::boolean))",
			[]any{house, user, false},
		},
	}
	for _, tt := range tests {
		e, err := Parse(tt.in)
		if err != nil {
			t.Fatalf("parse %q: %v", tt.in, err)
		}
		c, err := schema.Compile(e, 2, testNow, vars)
		if err != nil {
			t.Fatalf("compile %q: %v", tt.in, err)
		}
		if c.SQL != tt.sql {
			t.Errorf("%q\n got  %s\n want %s", tt.in, c.SQL, tt.sql)
		}
		if !reflect.DeepEqual(c.Args, tt.args) {
			t.Errorf("%q args\n got  %#v\n want %#v", tt.in, c.Args, tt.args)
		}
	}
}

func TestFormat(t *testing.T) {
	// Each text is in the form that Format writes, so it comes back as it is.
	for _, text := range []string{
		``,
		`name = "Soup"`,
		`servings >= 4`,
		`tags.slug IN ["dinner", "quick"]`,
		`tags.slug NOT IN ["a b"]`,
		`tags.id CONTAINS ALL [0198c1d2-0000-7000-8000-000000000001]`,
		`createdAt > $NOW-30d`,
		`servings IS NULL`,
		`servings IS NOT NULL`,
		`name LIKE "%so\"up\\%"`,
		`name NOT LIKE "x"`,
		`locked = true AND servings > 2 AND name != ""`,
		`locked = true OR servings > 2 AND name = "a"`,
		`(locked = true OR servings > 2) AND name = "a"`,
		`NOT (locked = true OR servings > 2)`,
		`NOT locked = true AND NOT (servings > 2 AND servings < 5)`,
	} {
		e, err := Parse(text)
		if err != nil {
			t.Errorf("Parse(%q): %v", text, err)
			continue
		}
		if got := Format(e); got != text {
			t.Errorf("Format(Parse(%q)) = %q", text, got)
		}
	}
	// A value that is not a bare word gets quotes, also when it says it has none.
	if got := Format(&Cond{Field: "name", Op: OpEq, Values: []Value{{Text: "two words"}}}); got != `name = "two words"` {
		t.Errorf("got %q", got)
	}
	if got := Format(&Cond{Field: "name", Op: OpEq, Values: []Value{{}}}); got != `name = ""` {
		t.Errorf("got %q", got)
	}
}

func TestParseMealie(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{``, ``},
		{`a = 1`, `a = 1`},
		// No order between AND and OR: the last operator joins first.
		{`a = 1 AND b = 2 OR c = 3`, `a = 1 AND (b = 2 OR c = 3)`},
		{`a = 1 OR b = 2 AND c = 3`, `a = 1 OR b = 2 AND c = 3`},
		{`a = 1 OR b = 2 AND c = 3 OR d = 4`, `a = 1 OR b = 2 AND (c = 3 OR d = 4)`},
		{`(a = 1 AND b = 2) OR c = 3`, `a = 1 AND b = 2 OR c = 3`},
		{`a = 1 AND (b = 2 OR c = 3) AND d = 4`, `a = 1 AND (b = 2 OR c = 3) AND d = 4`},
		{`recipe_category.id IN ["x","y"] AND last_made <= "$NOW-30d"`, `recipe_category.id IN ["x", "y"] AND last_made <= "$NOW-30d"`},
		{`rating IS NONE`, `rating IS NULL`},
		{`rating is not none`, `rating IS NOT NULL`},
	} {
		e, err := ParseMealie(c.in)
		if err != nil {
			t.Errorf("ParseMealie(%q): %v", c.in, err)
			continue
		}
		if got := Format(e); got != c.want {
			t.Errorf("ParseMealie(%q) gives %q, want %q", c.in, got, c.want)
		}
	}
	if _, err := Parse(`rating IS NONE`); err == nil {
		t.Error("Parse accepts IS NONE")
	}
	if _, err := ParseMealie(`a = 1 AND`); err == nil {
		t.Error("ParseMealie accepts a filter that ends with AND")
	}
	if _, err := ParseMealie(strings.Repeat("a = 1 AND ", MaxConditions) + "a = 1"); err == nil {
		t.Error("ParseMealie accepts too many conditions")
	}
}
