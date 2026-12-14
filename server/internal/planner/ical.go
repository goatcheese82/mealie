package planner

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	// The zones are in the program, so a small container image has them too.
	_ "time/tzdata"
	"unicode/utf8"
)

// Clock is a time of the day.
type Clock struct{ Hour, Minute int }

var clockText = regexp.MustCompile(`^([01][0-9]|2[0-3]):([0-5][0-9])$`)

// ParseClock reads a time of the day such as "18:30".
func ParseClock(text string) (Clock, bool) {
	m := clockText.FindStringSubmatch(text)
	if m == nil {
		return Clock{}, false
	}
	hour, _ := strconv.Atoi(m[1])
	minute, _ := strconv.Atoi(m[2])
	return Clock{Hour: hour, Minute: minute}, true
}

// Defaults of a feed.
const (
	// DefaultSummary and DefaultDescription are the texts of an event.
	DefaultSummary     = "${type}: ${title}"
	DefaultDescription = "${note}\n\n${url}"
	// DefaultLength is the length of an event that has a time.
	DefaultLength = time.Hour
	// MaxTemplate is the longest text for the summary or the description.
	MaxTemplate = 500
	// FeedPastDays is how many days before today a feed starts. Older
	// entries would make the feed larger with each poll of a calendar app.
	FeedPastDays = 90
	// refresh tells a calendar app how frequently to ask. Some apps ignore it.
	refresh = "PT1H"
)

// FeedOptions are what the address of a feed asks for.
type FeedOptions struct {
	// Types are the meals of the feed. Empty is all meals.
	Types []EntryType
	// NoTitles leaves out the entries that have no recipe.
	NoTitles bool
	// Zone is the time zone of the times. Nil is UTC.
	Zone *time.Location
	// Length is the length of an event that has a time. 0 is DefaultLength.
	Length time.Duration
	// Times has the start of each meal. A meal without a time is an event
	// for the whole day.
	Times map[EntryType]Clock
	// Summary and Description are the texts of an event, with ${field}
	// for the fields of the entry. Empty is the default text.
	Summary     string
	Description string
}

func (o FeedOptions) wants(e Entry) bool {
	if o.NoTitles && e.Recipe == nil {
		return false
	}
	if len(o.Types) == 0 {
		return true
	}
	for _, t := range o.Types {
		if string(t) == e.EntryType {
			return true
		}
	}
	return false
}

// typeNames are the names of the meals in a feed.
var typeNames = map[EntryType]string{
	Breakfast: "Breakfast", Lunch: "Lunch", Dinner: "Dinner", Side: "Side",
	Snack: "Snack", Drink: "Drink", Dessert: "Dessert",
}

// FeedFields are the fields that the text of an event can use.
var FeedFields = []string{
	"type", "title", "note", "url", "batches", "id", "slug", "servings", "yieldQuantity", "yieldText",
	"description", "totalTime", "prepTime", "cookTime", "tags", "categories", "tools",
}

// escapeText makes the value of a TEXT property (RFC 5545, 3.3.11).
// Control characters other than a line break are left out.
func escapeText(value string) string {
	value = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(value)
	var b strings.Builder
	for _, r := range value {
		switch {
		case r == '\\':
			b.WriteString(`\\`)
		case r == ';':
			b.WriteString(`\;`)
		case r == ',':
			b.WriteString(`\,`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteByte(' ')
		case r < 0x20 || r == 0x7f || r == utf8.RuneError:
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

var (
	mergeField = regexp.MustCompile(`\$\{(\w+)\}`)
	emptyLines = regexp.MustCompile(`\n{3,}`)
)

// render puts the fields in a template. A field that the entry does not
// have is empty.
func render(template string, fields map[string]string) string {
	text := mergeField.ReplaceAllStringFunc(template, func(m string) string {
		return fields[m[2:len(m)-1]]
	})
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text)
	// An empty field must not leave empty lines.
	return strings.TrimSpace(emptyLines.ReplaceAllString(text, "\n\n"))
}

// fold cuts a content line into lines of at most 75 bytes (RFC 5545,
// 3.1). It does not cut a character in two.
func fold(line string) string {
	const limit = 75
	if len(line) <= limit {
		return line
	}
	var b strings.Builder
	used := 0
	for _, r := range line {
		size := utf8.RuneLen(r)
		if used+size > limit {
			// The space at the start of the next line counts for its length.
			b.WriteString("\r\n ")
			used = 1
		}
		b.WriteRune(r)
		used += size
	}
	return b.String()
}

func number(value float64) string {
	return strconv.FormatFloat(value, 'g', 6, 64)
}

// timeText is the time that a recipe needs: the words of the recipe, or
// the seconds as text.
func timeText(text string, seconds *int32) string {
	if text != "" || seconds == nil || *seconds <= 0 {
		return text
	}
	minutes := (*seconds + 30) / 60
	switch hours := minutes / 60; {
	case hours == 0:
		return fmt.Sprintf("%d min", minutes)
	case minutes%60 == 0:
		return fmt.Sprintf("%d h", hours)
	default:
		return fmt.Sprintf("%d h %d min", hours, minutes%60)
	}
}

func names[T any](list []T, name func(T) string) string {
	out := make([]string, len(list))
	for i, v := range list {
		out[i] = name(v)
	}
	return strings.Join(out, ", ")
}

func utc(t time.Time) string { return t.UTC().Format("20060102T150405Z") }

// fields gives the values for the text of the event of an entry.
func (e Entry) fields(baseURL string) map[string]string {
	t := typeNames[EntryType(e.EntryType)]
	if t == "" {
		t = e.EntryType
	}
	f := map[string]string{"type": t, "title": e.Title, "note": e.Note}
	r := e.Recipe
	if r == nil {
		return f
	}
	if f["title"] == "" {
		f["title"] = r.Name
	}
	f["url"] = baseURL + "/recipe/" + r.Slug
	f["id"] = r.ID.String()
	f["slug"] = r.Slug
	f["batches"] = number(e.RecipeScale)
	// 0 means that the recipe does not say.
	if r.Servings > 0 {
		f["servings"] = number(r.Servings * e.RecipeScale)
	}
	if r.YieldQuantity > 0 {
		f["yieldQuantity"] = number(r.YieldQuantity * e.RecipeScale)
	}
	f["yieldText"] = r.YieldText
	f["description"] = r.Description
	f["totalTime"] = timeText(r.TotalTime, r.TotalSeconds)
	f["prepTime"] = timeText(r.PrepTime, r.PrepSeconds)
	f["cookTime"] = timeText(r.PerformTime, r.PerformSeconds)
	f["tags"] = names(r.Tags, func(t recipeRef) string { return t.Name })
	f["categories"] = names(r.Categories, func(t recipeRef) string { return t.Name })
	f["tools"] = names(r.Tools, func(t recipeRef) string { return t.Name })
	return f
}

// calendar writes the entries as an iCalendar file (RFC 5545). The same
// entries give the same file, so that a calendar app can ask if the file
// changed.
func calendar(entries []Entry, opt FeedOptions, name, baseURL string) []byte {
	zone := opt.Zone
	if zone == nil {
		zone = time.UTC
	}
	length := opt.Length
	if length <= 0 {
		length = DefaultLength
	}
	summary, description := opt.Summary, opt.Description
	if summary == "" {
		summary = DefaultSummary
	}
	if description == "" {
		description = DefaultDescription
	}

	lines := []string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//Mealie//Meal plan//EN",
		"CALSCALE:GREGORIAN",
		"METHOD:PUBLISH",
		"NAME:" + escapeText(name),
		"X-WR-CALNAME:" + escapeText(name),
		"REFRESH-INTERVAL;VALUE=DURATION:" + refresh,
		"X-PUBLISHED-TTL:" + refresh,
	}
	if opt.Zone != nil {
		lines = append(lines, "X-WR-TIMEZONE:"+escapeText(opt.Zone.String()))
	}
	for _, e := range entries {
		if !opt.wants(e) {
			continue
		}
		f := e.fields(baseURL)
		// A change of the recipe, such as a new name, changes the event too.
		changed := e.UpdatedAt
		if e.Recipe != nil && e.Recipe.UpdatedAt.After(changed) {
			changed = e.Recipe.UpdatedAt
		}
		lines = append(lines,
			"BEGIN:VEVENT",
			"UID:meal-plan-"+e.ID.String()+"@mealie",
			"DTSTAMP:"+utc(changed),
			"LAST-MODIFIED:"+utc(changed),
			// The plan has no count of its changes. The time only goes up, so it does the same work.
			"SEQUENCE:"+strconv.FormatInt(changed.Unix(), 10),
		)
		at, timed := opt.Times[EntryType(e.EntryType)]
		if timed && e.EndDay == nil {
			y, m, d := e.Day.Date()
			start := time.Date(y, m, d, at.Hour, at.Minute, 0, 0, zone)
			lines = append(lines, "DTSTART:"+utc(start), "DTEND:"+utc(start.Add(length)))
		} else {
			// An entry for a week is not at a time of a day. DTEND is the
			// day after the last day.
			last := e.Day
			if e.EndDay != nil {
				last = *e.EndDay
			}
			lines = append(lines,
				"DTSTART;VALUE=DATE:"+e.Day.Format("20060102"),
				"DTEND;VALUE=DATE:"+last.AddDate(0, 0, 1).Format("20060102"),
			)
		}
		lines = append(lines, "SUMMARY:"+escapeText(render(summary, f)))
		categories := []string{escapeText(f["type"])}
		if e.Recipe != nil {
			for _, c := range e.Recipe.Categories {
				categories = append(categories, escapeText(c.Name))
			}
		}
		lines = append(lines, "CATEGORIES:"+strings.Join(categories, ","))
		if text := render(description, f); text != "" {
			lines = append(lines, "DESCRIPTION:"+escapeText(text))
		}
		if f["url"] != "" {
			lines = append(lines, "URL:"+f["url"])
		}
		// The meal does not make the person busy in the calendar.
		lines = append(lines, "TRANSP:TRANSPARENT", "END:VEVENT")
	}
	lines = append(lines, "END:VCALENDAR")

	var b strings.Builder
	for _, l := range lines {
		b.WriteString(fold(l))
		b.WriteString("\r\n")
	}
	return []byte(b.String())
}
