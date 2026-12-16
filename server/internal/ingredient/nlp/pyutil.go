package nlp

import (
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/dlclark/regexp2"
)

// This file holds small helpers that behave as Python's do, so that the
// port gives the same answers as the library it ports.

// pyIsSpace is Python's str.isspace for one character.
func pyIsSpace(r rune) bool {
	switch r {
	case 0x1c, 0x1d, 0x1e, 0x1f:
		return true
	}
	return unicode.IsSpace(r)
}

// pySplit is Python's str.split() with no arguments.
func pySplit(s string) []string {
	return strings.FieldsFunc(s, pyIsSpace)
}

// pyStrip is Python's str.strip() with no arguments.
func pyStrip(s string) string {
	return strings.TrimFunc(s, pyIsSpace)
}

// pyIsDecimal is Python's str.isdecimal for one character.
func pyIsDecimal(r rune) bool {
	return unicode.Is(unicode.Nd, r)
}

// pyIsDigit is Python's str.isdigit for one character: decimal digits
// and the digits that have no decimal use, such as superscripts.
func pyIsDigit(r rune) bool {
	if pyIsDecimal(r) {
		return true
	}
	switch {
	case r == 0xb2 || r == 0xb3 || r == 0xb9:
		return true
	case r == 0x2070 || (r >= 0x2074 && r <= 0x2079):
		return true
	case r >= 0x2080 && r <= 0x2089:
		return true
	case r >= 0x2460 && r <= 0x2468, r >= 0x2474 && r <= 0x247c, r >= 0x2488 && r <= 0x2490:
		return true
	case r == 0x24ea || (r >= 0x24f5 && r <= 0x24fd) || r == 0x24ff:
		return true
	case r >= 0x2776 && r <= 0x277e, r >= 0x2780 && r <= 0x2788, r >= 0x278a && r <= 0x2792:
		return true
	}
	return false
}

// pyStrIsDigit is Python's str.isdigit.
func pyStrIsDigit(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !pyIsDigit(r) {
			return false
		}
	}
	return true
}

// pyIsASCII is Python's str.isascii.
func pyIsASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// asciiDigits turns every decimal digit into its ASCII form, as Python's
// float() and Fraction() read them.
func asciiDigits(s string) string {
	if pyIsASCII(s) {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		if r >= 0x80 && pyIsDecimal(r) {
			b.WriteRune('0' + rune(digitValue(r)))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// digitValue is the value of a decimal digit: every block of decimal
// digits in Unicode runs from zero to nine.
func digitValue(r rune) int {
	for d := 0; d < 10; d++ {
		if !unicode.Is(unicode.Nd, r-rune(d)) {
			return d - 1
		}
	}
	return 9
}

var (
	pyFloatRe    = regexp.MustCompile(`^[+-]?(?:\d(?:_?\d)*(?:\.(?:\d(?:_?\d)*)?)?|\.\d(?:_?\d)*)(?:[eE][+-]?\d(?:_?\d)*)?$`)
	pyFloatSpRe  = regexp.MustCompile(`(?i)^[+-]?(?:inf|infinity|nan)$`)
	pyFractionRe = regexp.MustCompile(`(?i)^([+-]?)(\d*|\d+(?:_\d+)*)(?:/(\d+(?:_\d+)*)|(?:\.(\d*|\d+(?:_\d+)*))?(?:e([+-]?\d+(?:_\d+)*))?)$`)
)

// pyFloatOK says whether Python's float() reads s.
func pyFloatOK(s string) bool {
	s = asciiDigits(pyStrip(s))
	return pyFloatRe.MatchString(s) || pyFloatSpRe.MatchString(s)
}

// pyFraction is Python's Fraction(s) for a string. ok is false where
// Python raises ValueError.
func pyFraction(s string) (*big.Rat, bool) {
	s = asciiDigits(pyStrip(s))
	m := pyFractionRe.FindStringSubmatch(s)
	if m == nil {
		return nil, false
	}
	// Python requires a digit, or a point and a digit, after the sign.
	rest := s[len(m[1]):]
	if rest == "" || !(rest[0] >= '0' && rest[0] <= '9' || (rest[0] == '.' && len(rest) > 1 && rest[1] >= '0' && rest[1] <= '9')) {
		return nil, false
	}
	clean := strings.ReplaceAll(s, "_", "")
	r, ok := new(big.Rat).SetString(clean)
	if !ok {
		// big.Rat does not read "1." or ".5e3" in every form; build it.
		return nil, false
	}
	return r, true
}

// pySum is Python's built-in sum() over floats, which adds with
// compensation since Python 3.12.
func pySum(values []float64) float64 {
	total, c := 0.0, 0.0
	for _, x := range values {
		t := total + x
		if math.Abs(total) >= math.Abs(x) {
			c += (total - t) + x
		} else {
			c += (x - t) + total
		}
		total = t
	}
	if c != 0 && !math.IsInf(c, 0) && !math.IsNaN(c) {
		total += c
	}
	return total
}

// pyMean is the parser's _mean: sum() divided by the count.
func pyMean(values []float64) float64 {
	return pySum(values) / float64(len(values))
}

// pyRound6 is Python's round(x, 6).
func pyRound6(x float64) float64 {
	if math.IsInf(x, 0) || math.IsNaN(x) {
		return x
	}
	v, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'f', 6, 64), 64)
	return v
}

// pyLower is Python's str.lower.
func pyLower(s string) string {
	return strings.ToLower(s)
}

// runes helps with Python's slicing, which counts characters.
func runeLen(s string) int {
	return len([]rune(s))
}

// sliceRunes is Python's s[a:b] where negative bounds count from the end.
func sliceRunes(s string, a, b int) string {
	r := []rune(s)
	n := len(r)
	clamp := func(i int) int {
		if i < 0 {
			i += n
			if i < 0 {
				i = 0
			}
		}
		if i > n {
			i = n
		}
		return i
	}
	a, b = clamp(a), clamp(b)
	if a >= b {
		return ""
	}
	return string(r[a:b])
}

// lastRunes is Python's s[-n:].
func lastRunes(s string, n int) string {
	r := []rune(s)
	if n >= len(r) {
		return s
	}
	return string(r[len(r)-n:])
}

// firstRunes is Python's s[:n].
func firstRunes(s string, n int) string {
	r := []rune(s)
	if n >= len(r) {
		return s
	}
	return string(r[:n])
}

// group returns a captured group of a match, empty where the group did
// not take part, as Python's re.sub fills a template.
func group(m *regexp2.Match, i int) string {
	g := m.GroupByNumber(i)
	if g == nil || len(g.Captures) == 0 {
		return ""
	}
	return g.String()
}

// reSub is Python's re.sub(pattern, func, s).
func reSub(re *regexp2.Regexp, s string, f func(m *regexp2.Match) string) string {
	out, err := re.ReplaceFunc(s, func(m regexp2.Match) string { return f(&m) }, -1, -1)
	if err != nil {
		return s
	}
	return out
}

// reFindAll returns every match of re in s, as Python's finditer does.
func reFindAll(re *regexp2.Regexp, s string) []*regexp2.Match {
	var out []*regexp2.Match
	m, _ := re.FindStringMatch(s)
	for m != nil {
		out = append(out, m)
		m, _ = re.FindNextMatch(m)
	}
	return out
}

// reSearch is Python's re.search: whether re matches anywhere in s.
func reSearch(re *regexp2.Regexp, s string) bool {
	ok, _ := re.MatchString(s)
	return ok
}

// pyBool is how Python writes a bool in an f-string.
func pyBool(b bool) string {
	if b {
		return "True"
	}
	return "False"
}

type matchT = regexp2.Match
