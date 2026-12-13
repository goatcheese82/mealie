// Package ingredient reads an ingredient line such as "2 cups flour, sifted"
// and finds its quantity, unit, food and note.
//
// The reader works with rules, not with a language model. It knows numbers
// in the forms that recipes use, the units of the group and common English
// units, and it compares the name of the food with the foods of the group.
package ingredient

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// fold makes a key from a name: lower case, no accents, hyphens as spaces,
// no periods, one space between words. Two names with the same key are the
// same name to the reader.
func fold(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		switch {
		case unicode.Is(unicode.Mn, r), r == '.':
		case r == '-', r == '‐', r == '‑', r == '_', unicode.IsSpace(r):
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// vulgar gives the fraction characters as text.
var vulgar = map[rune]string{
	'¼': "1/4", '½': "1/2", '¾': "3/4", '⅐': "1/7", '⅑': "1/9", '⅒': "1/10", '⅓': "1/3", '⅔': "2/3",
	'⅕': "1/5", '⅖': "2/5", '⅗': "3/5", '⅘': "4/5", '⅙': "1/6", '⅚': "5/6", '⅛': "1/8", '⅜': "3/8",
	'⅝': "5/8", '⅞': "7/8",
}

// bullets are the characters that sites put before a line.
const bullets = "-–—•*·▢□☐◦▪■▫● \t"

// clean prepares a line: fraction characters become text ("1½" is
// "1 1/2"), each kind of space becomes a space, and the bullet at the
// start and the footnote stars at the end go away.
func clean(line string) string {
	var b strings.Builder
	for _, r := range line {
		switch f := vulgar[r]; {
		case f != "":
			b.WriteString(" " + f + " ")
		case r == '⁄', r == '∕':
			b.WriteByte('/')
		case r == 0x200b, r == 0xfeff: // zero-width space and byte order mark
		case unicode.IsSpace(r), unicode.IsControl(r):
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	s := strings.TrimLeft(b.String(), bullets)
	s = strings.TrimRight(s, " ")
	for strings.HasSuffix(s, "*") {
		s = strings.TrimRight(strings.TrimSuffix(s, "*"), " ")
	}
	return strings.Join(strings.Fields(s), " ")
}

// splitParens takes the text in parentheses out of s. It returns s
// without them and the text of each one. A line that is all in
// parentheses, or that has a parenthesis without its partner, stays as it is.
func splitParens(s string) (string, []string) {
	var rest, cur strings.Builder
	var parens []string
	depth := 0
	for _, r := range s {
		switch {
		case r == '(' || r == '（':
			if depth > 0 {
				cur.WriteRune(r)
			}
			depth++
		case (r == ')' || r == '）') && depth > 0:
			depth--
			if depth > 0 {
				cur.WriteRune(r)
				continue
			}
			if text := strings.TrimSpace(cur.String()); text != "" {
				parens = append(parens, text)
			}
			cur.Reset()
			rest.WriteByte(' ')
		case depth > 0:
			cur.WriteRune(r)
		default:
			rest.WriteRune(r)
		}
	}
	out := strings.Join(strings.Fields(rest.String()), " ")
	if depth != 0 || out == "" {
		return s, nil
	}
	out = strings.ReplaceAll(out, " ,", ",")
	return strings.TrimSpace(out), parens
}

// joinNotes joins the parts of a note that are not empty.
func joinNotes(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p = strings.Trim(strings.TrimSpace(p), ",;"); strings.TrimSpace(p) != "" {
			out = append(out, strings.TrimSpace(p))
		}
	}
	return strings.Join(out, ", ")
}
