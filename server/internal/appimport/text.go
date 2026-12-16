package appimport

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"

	"github.com/goatcheese82/mealie/server/internal/scrape"
)

// The limits of the organizers of one recipe, as those of a page.
const (
	maxOrganizers = 30
	maxOrganizer  = 128
)

// oneLine gives the text on one line, with single spaces.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// clip keeps at most n bytes of s, and no part of a character.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}

// decode gives text in UTF-8. Text that is not UTF-8 is taken as
// Windows-1252, the code page of the Windows apps.
func decode(data []byte) string {
	data = []byte(strings.TrimPrefix(string(data), "\uFEFF"))
	if utf8.Valid(data) {
		return string(data)
	}
	out, err := charmap.Windows1252.NewDecoder().Bytes(data)
	if err != nil {
		return strings.ToValidUTF8(string(data), "")
	}
	return string(out)
}

// lines gives the lines of the text that have text, trimmed.
func lines(s string) []string {
	out := []string{}
	for line := range strings.SplitSeq(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

var blankLine = regexp.MustCompile(`\n[ \t\r]*\n`)

// paragraphs gives the parts of the text between empty lines.
func paragraphs(s string) []string {
	out := []string{}
	for _, p := range blankLine.Split(strings.ReplaceAll(s, "\r\n", "\n"), -1) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// textLines makes lines of a recipe from text.
func textLines(list []string) []scrape.TextLine {
	out := make([]scrape.TextLine, 0, len(list))
	for _, s := range list {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, scrape.TextLine{Text: s})
		}
	}
	return out
}

var (
	numbered = regexp.MustCompile(`^\d+[.)](?:\s+|$)(.*)$`)
	bullet   = regexp.MustCompile(`^[-*•]\s+(.*)$`)
)

// stripNumber takes the number off a step such as "2. Bake it".
func stripNumber(s string) string {
	s = strings.TrimSpace(s)
	if m := numbered.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return s
}

// dropHeading takes away a first line such as "Instructions", which is
// not a step.
func dropHeading(text string) string {
	first, rest, _ := strings.Cut(strings.TrimLeft(text, " \t\r\n"), "\n")
	switch strings.ToLower(strings.TrimRight(strings.TrimSpace(first), ":")) {
	case "instructions", "directions", "method", "preparation":
		return rest
	}
	return text
}

// steps splits the directions of a recipe into steps. A numbered or
// bulleted line starts a step, and the lines after it are part of it.
// Without numbers or bullets, a paragraph is a step, and when the text has
// no empty line, a line is a step.
func steps(text string) []scrape.TextLine {
	text = dropHeading(strings.ReplaceAll(text, "\r\n", "\n"))
	all := lines(text)
	marked := false
	for _, l := range all {
		marked = marked || numbered.MatchString(l) || bullet.MatchString(l)
	}
	if !marked {
		if parts := paragraphs(text); len(parts) > 1 {
			return textLines(parts)
		}
		return textLines(all)
	}
	var out []string
	for _, l := range all {
		if m := numbered.FindStringSubmatch(l); m != nil {
			out = append(out, m[1])
		} else if m := bullet.FindStringSubmatch(l); m != nil {
			out = append(out, m[1])
		} else if len(out) > 0 {
			out[len(out)-1] += "\n" + l
		} else {
			out = append(out, l)
		}
	}
	return textLines(out)
}

// split gives the items of a list such as "a, b, c", trimmed.
func split(s, sep string) []string {
	out := []string{}
	for part := range strings.SplitSeq(s, sep) {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// organizers gives the names of tags or categories: trimmed, each one once,
// within the limits of a recipe.
func organizers(names []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, n := range names {
		n = clip(oneLine(n), maxOrganizer)
		key := strings.ToLower(n)
		if n == "" || seen[key] || len(out) >= maxOrganizers {
			continue
		}
		seen[key] = true
		out = append(out, n)
	}
	return out
}

var bareNumber = regexp.MustCompile(`^\d+(\.\d+)?$`)

// minutes gives a time that an app has as a number of minutes as an ISO
// 8601 duration. Other text stays as it is.
func minutes(text string) string {
	text = strings.TrimSpace(text)
	if !bareNumber.MatchString(text) {
		return text
	}
	n, err := strconv.ParseFloat(text, 64)
	if err != nil || n <= 0 {
		return ""
	}
	return "PT" + strconv.Itoa(int(n+0.5)) + "M"
}

// minutesOf gives a number of minutes as an ISO 8601 duration, or empty.
func minutesOf(n float64) string {
	if n <= 0 {
		return ""
	}
	return "PT" + strconv.Itoa(int(n+0.5)) + "M"
}

// draft makes the draft of a recipe from its fields and organizers.
func draft(f scrape.Fields, tags, categories []string) scrape.Draft {
	d := f.Draft()
	d.Tags, d.Categories = organizers(tags), organizers(categories)
	return d
}

// rating reads a rating such as "4" or "4.5".
func rating(s string) float64 {
	n, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0
	}
	return n
}

// nutrition maps the names of the nutrients that apps use to the names that a recipe keeps.
var nutrition = map[string]string{
	"calories": "calories", "energy": "calories",
	"carbohydrate": "carbohydrateContent", "carbohydrates": "carbohydrateContent", "carbs": "carbohydrateContent",
	"totalcarbohydrate": "carbohydrateContent", "dietaryfiber": "fiberContent",
	"cholesterol": "cholesterolContent",
	"fat":         "fatContent", "totalfat": "fatContent",
	"fiber": "fiberContent", "fibre": "fiberContent",
	"protein":      "proteinContent",
	"saturatedfat": "saturatedFatContent",
	"sodium":       "sodiumContent",
	"sugar":        "sugarContent", "sugars": "sugarContent",
	"transfat":       "transFatContent",
	"unsaturatedfat": "unsaturatedFatContent",
}

// nutrient gives the name that a recipe keeps for the name of a nutrient
// in an app, such as "Saturated Fat" or "saturatedFatContent".
func nutrient(name string) string {
	key := strings.ToLower(strings.NewReplacer(" ", "", "_", "", "-", "").Replace(strings.TrimSpace(name)))
	key = strings.TrimSuffix(key, "content")
	return nutrition[key]
}

// nutritionLines reads lines such as "protein : 3 g".
func nutritionLines(text string) map[string]string {
	out := map[string]string{}
	for _, l := range lines(text) {
		name, amount, ok := strings.Cut(l, ":")
		if !ok {
			continue
		}
		if key := nutrient(name); key != "" && strings.TrimSpace(amount) != "" {
			out[key] = strings.TrimSpace(amount)
		}
	}
	return out
}

// duration gives a time of an app, without a duration of zero such as "PT0S".
func duration(s string) string {
	s = strings.TrimSpace(s)
	if up := strings.ToUpper(s); strings.HasPrefix(up, "P") && strings.Trim(up, "PT0DHMS.") == "" {
		return ""
	}
	return s
}

// amountOf reads an amount such as "2", "1.5", "1/4" or "1 1/2". It is 0
// when the text is not one.
func amountOf(s string) float64 {
	total := 0.0
	for part := range strings.FieldsSeq(s) {
		if num, den, ok := strings.Cut(part, "/"); ok {
			n, err1 := strconv.ParseFloat(num, 64)
			d, err2 := strconv.ParseFloat(den, 64)
			if err1 != nil || err2 != nil || d == 0 {
				return 0
			}
			total += n / d
			continue
		}
		n, err := strconv.ParseFloat(part, 64)
		if err != nil {
			return 0
		}
		total += n
	}
	return total
}
