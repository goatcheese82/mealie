package planner

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/store"
)

func TestParseClock(t *testing.T) {
	for text, want := range map[string]Clock{"00:00": {0, 0}, "08:05": {8, 5}, "23:59": {23, 59}} {
		if got, ok := ParseClock(text); !ok || got != want {
			t.Errorf("ParseClock(%q) = %v, %v", text, got, ok)
		}
	}
	for _, text := range []string{"", "8:00", "24:00", "12:60", "12:5", "noon", "12:00:00", " 12:00"} {
		if _, ok := ParseClock(text); ok {
			t.Errorf("ParseClock(%q) is ok", text)
		}
	}
}

func TestEscapeText(t *testing.T) {
	for in, want := range map[string]string{
		"Soup":                "Soup",
		`a\b; c, d`:           `a\\b\; c\, d`,
		"one\r\ntwo\rthree\n": `one\ntwo\nthree\n`,
		"tab\there":           "tab here",
		"bell\x07 and\x7f":    "bell and",
		"Crème brûlée 🍮":      "Crème brûlée 🍮",
		"bad\xff byte":        "bad byte",
	} {
		if got := escapeText(in); got != want {
			t.Errorf("escapeText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRender(t *testing.T) {
	fields := map[string]string{"type": "Dinner", "title": "Soup", "note": "", "url": "http://x/recipe/soup"}
	for template, want := range map[string]string{
		"${type}: ${title}":               "Dinner: Soup",
		"${note}\n\n${url}":               "http://x/recipe/soup",
		"${title}\n\n${note}\n\n${url}":   "Soup\n\nhttp://x/recipe/soup",
		"${nothing}${title} $title ${ti}": "Soup $title",
		"no fields":                       "no fields",
		// The value of a field is not read as a template.
		"${url}${url}": "http://x/recipe/souphttp://x/recipe/soup",
	} {
		if got := render(template, fields); got != want {
			t.Errorf("render(%q) = %q, want %q", template, got, want)
		}
	}
	if got := render("${title}", map[string]string{"title": "${url}"}); got != "${url}" {
		t.Errorf("a field in a value: %q", got)
	}
}

func TestFold(t *testing.T) {
	if got := fold(strings.Repeat("a", 75)); strings.Contains(got, "\r\n") {
		t.Errorf("a line of 75 bytes is cut: %q", got)
	}
	for _, line := range []string{
		strings.Repeat("a", 76),
		"SUMMARY:" + strings.Repeat("é", 100),
		"SUMMARY:" + strings.Repeat("🍮", 60),
		strings.Repeat("abc ", 80),
	} {
		got := fold(line)
		parts := strings.Split(got, "\r\n")
		if len(parts) < 2 {
			t.Errorf("no cut in %q", got)
		}
		for i, p := range parts {
			if len(p) > 75 || !utf8.ValidString(p) {
				t.Errorf("part %d has %d bytes or a cut character: %q", i, len(p), p)
			}
			if i > 0 && !strings.HasPrefix(p, " ") {
				t.Errorf("part %d does not start with a space: %q", i, p)
			}
		}
		// A reader takes the line break and the space away.
		if back := strings.ReplaceAll(got, "\r\n ", ""); back != line {
			t.Errorf("unfolded: %q, want %q", back, line)
		}
	}
}

func TestTimeText(t *testing.T) {
	sec := func(n int32) *int32 { return &n }
	for want, got := range map[string]string{
		"about an hour": timeText("about an hour", sec(60)),
		"":              timeText("", nil),
		"45 min":        timeText("", sec(2700)),
		"2 h":           timeText("", sec(7200)),
		"1 h 30 min":    timeText("", sec(5400)),
		"1 min":         timeText("", sec(40)),
	} {
		if got != want {
			t.Errorf("timeText: %q, want %q", got, want)
		}
	}
}

func TestCalendar(t *testing.T) {
	id := func(n byte) uuid.UUID { return uuid.UUID{15: n} }
	at := func(day, hour int) time.Time { return time.Date(2026, 12, day, hour, 0, 0, 0, time.UTC) }
	endOfWeek := Day(2026, 12, 20)
	soup := &recipes.Summary{
		Recipe: store.Recipe{
			ID: id(9), Name: "Tomato soup", Slug: "tomato-soup", Servings: 4, Description: "Red; warm, good",
			UpdatedAt: at(10, 9),
		},
		Categories: []recipes.Ref{{Name: "Soups, stews"}, {Name: "Dinner"}},
		Tags:       []recipes.Ref{{Name: "quick"}, {Name: "vegan"}},
	}
	entry := func(n byte, day int, typ EntryType, title, note string, r *recipes.Summary) Entry {
		e := Entry{MealPlanEntry: store.MealPlanEntry{
			ID: id(n), Day: Day(2026, 12, day), EntryType: string(typ), Title: title, Note: note,
			RecipeScale: 1, UpdatedAt: at(1, 8),
		}, Recipe: r}
		if r != nil {
			e.RecipeID = &r.ID
		}
		return e
	}
	week := entry(1, 14, Snack, "Fruit", "", nil)
	week.EndDay = &endOfWeek
	double := entry(2, 14, Dinner, "", "Use the big pot\nand the ladle", soup)
	double.RecipeScale = 2
	// The entry changed after the recipe.
	double.UpdatedAt = at(12, 7)
	entries := []Entry{week, double, entry(3, 15, Lunch, "Leftovers", "", nil), entry(4, 15, Dinner, "Soup again", "", soup)}

	lines := func(text string) string { return strings.ReplaceAll(strings.TrimSpace(text), "\n", "\r\n") + "\r\n" }

	t.Run("the default feed has events for whole days", func(t *testing.T) {
		got := string(calendar(entries, FeedOptions{}, "Mealie - Smiths, Home", "https://mealie.example"))
		want := lines(`
BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Mealie//Meal plan//EN
CALSCALE:GREGORIAN
METHOD:PUBLISH
NAME:Mealie - Smiths\, Home
X-WR-CALNAME:Mealie - Smiths\, Home
REFRESH-INTERVAL;VALUE=DURATION:PT1H
X-PUBLISHED-TTL:PT1H
BEGIN:VEVENT
UID:meal-plan-00000000-0000-0000-0000-000000000001@mealie
DTSTAMP:20261201T080000Z
LAST-MODIFIED:20261201T080000Z
SEQUENCE:1796112000
DTSTART;VALUE=DATE:20261214
DTEND;VALUE=DATE:20261221
SUMMARY:Snack: Fruit
CATEGORIES:Snack
TRANSP:TRANSPARENT
END:VEVENT
BEGIN:VEVENT
UID:meal-plan-00000000-0000-0000-0000-000000000002@mealie
DTSTAMP:20261212T070000Z
LAST-MODIFIED:20261212T070000Z
SEQUENCE:1797058800
DTSTART;VALUE=DATE:20261214
DTEND;VALUE=DATE:20261215
SUMMARY:Dinner: Tomato soup
CATEGORIES:Dinner,Soups\, stews,Dinner
DESCRIPTION:Use the big pot\nand the ladle\n\nhttps://mealie.example/recipe
 /tomato-soup
URL:https://mealie.example/recipe/tomato-soup
TRANSP:TRANSPARENT
END:VEVENT
BEGIN:VEVENT
UID:meal-plan-00000000-0000-0000-0000-000000000003@mealie
DTSTAMP:20261201T080000Z
LAST-MODIFIED:20261201T080000Z
SEQUENCE:1796112000
DTSTART;VALUE=DATE:20261215
DTEND;VALUE=DATE:20261216
SUMMARY:Lunch: Leftovers
CATEGORIES:Lunch
TRANSP:TRANSPARENT
END:VEVENT
BEGIN:VEVENT
UID:meal-plan-00000000-0000-0000-0000-000000000004@mealie
DTSTAMP:20261210T090000Z
LAST-MODIFIED:20261210T090000Z
SEQUENCE:1796893200
DTSTART;VALUE=DATE:20261215
DTEND;VALUE=DATE:20261216
SUMMARY:Dinner: Soup again
CATEGORIES:Dinner,Soups\, stews,Dinner
DESCRIPTION:https://mealie.example/recipe/tomato-soup
URL:https://mealie.example/recipe/tomato-soup
TRANSP:TRANSPARENT
END:VEVENT
END:VCALENDAR`)
		if got != want {
			t.Errorf("calendar:\n%s\nwant:\n%s", got, want)
		}
		if again := string(calendar(entries, FeedOptions{}, "Mealie - Smiths, Home", "https://mealie.example")); again != got {
			t.Error("the same entries give another file")
		}
	})

	t.Run("options", func(t *testing.T) {
		berlin, err := time.LoadLocation("Europe/Berlin")
		if err != nil {
			t.Fatal(err)
		}
		got := string(calendar(entries, FeedOptions{
			Types: []EntryType{Dinner, Snack}, NoTitles: true, Zone: berlin, Length: 45 * time.Minute,
			Times:       map[EntryType]Clock{Dinner: {18, 30}, Snack: {15, 0}},
			Summary:     "${title} (${servings})",
			Description: "${batches} x, ${tags}; ${description}",
		}, "Mealie", "https://mealie.example"))
		for _, want := range []string{
			"X-WR-TIMEZONE:Europe/Berlin\r\n",
			// 18:30 in Berlin in the winter is 17:30 UTC.
			"DTSTART:20261214T173000Z\r\nDTEND:20261214T181500Z\r\n",
			"SUMMARY:Tomato soup (8)\r\n",
			`DESCRIPTION:2 x\, quick\, vegan\; Red\; warm\, good` + "\r\n",
			"SUMMARY:Soup again (4)\r\n",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("no %q in:\n%s", want, got)
			}
		}
		// The entries without a recipe are not there, and the lunch is not there.
		for _, not := range []string{"Fruit", "Leftovers", "VALUE=DATE"} {
			if strings.Contains(got, not) {
				t.Errorf("%q is in:\n%s", not, got)
			}
		}
		if n := strings.Count(got, "BEGIN:VEVENT"); n != 2 {
			t.Errorf("%d events, want 2", n)
		}
	})

	t.Run("an entry for a week has no time", func(t *testing.T) {
		got := string(calendar([]Entry{week}, FeedOptions{Times: map[EntryType]Clock{Snack: {15, 0}}}, "Mealie", ""))
		if !strings.Contains(got, "DTSTART;VALUE=DATE:20261214\r\nDTEND;VALUE=DATE:20261221\r\n") {
			t.Errorf("the week entry:\n%s", got)
		}
	})

	t.Run("summer time", func(t *testing.T) {
		ny, err := time.LoadLocation("America/New_York")
		if err != nil {
			t.Fatal(err)
		}
		july := entry(5, 1, Dinner, "Grill", "", nil)
		july.Day = Day(2026, 7, 4)
		got := string(calendar([]Entry{july, entry(6, 14, Dinner, "Stew", "", nil)},
			FeedOptions{Zone: ny, Times: map[EntryType]Clock{Dinner: {18, 0}}}, "Mealie", ""))
		// 18:00 in New York is 22:00 UTC in the summer and 23:00 UTC in the winter.
		for _, want := range []string{"DTSTART:20260704T220000Z\r\nDTEND:20260704T230000Z", "DTSTART:20261214T230000Z\r\nDTEND:20261215T000000Z"} {
			if !strings.Contains(got, want) {
				t.Errorf("no %q in:\n%s", want, got)
			}
		}
	})
}
