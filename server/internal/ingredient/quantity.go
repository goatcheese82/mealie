package ingredient

import (
	"regexp"
	"strconv"
	"strings"
)

// numberRe finds a number at the start of a text: a whole number with a
// fraction ("1 1/2", "1-1/2"), a fraction ("3/4") or a decimal number
// ("2", "1.5", "1,5").
var numberRe = regexp.MustCompile(`^(?:(\d+)(?:\s+|-)(\d+)\s*/\s*(\d+)|(\d+)\s*/\s*(\d+)|(\d+(?:[.,]\d+)?))`)

// thousandsRe is a number such as "1,500", where the comma groups digits.
var thousandsRe = regexp.MustCompile(`^[1-9]\d{0,2},\d{3}$`)

// rangeRe is what stands between the two numbers of a range.
var rangeRe = regexp.MustCompile(`^(?:\s*[-–—]\s*|\s+(?:to|or)\s+)`)

// maxQuantity keeps a quantity in the range that the database and the
// user interface can show.
const maxQuantity = 1e9

// number reads a number at the start of s. n is the length of its text.
func number(s string) (v float64, n int, ok bool) {
	m := numberRe.FindStringSubmatch(s)
	if m == nil {
		return 0, 0, false
	}
	switch {
	case m[1] != "":
		whole, num, den := atof(m[1]), atof(m[2]), atof(m[3])
		if den == 0 {
			return 0, 0, false
		}
		v = whole + num/den
	case m[4] != "":
		num, den := atof(m[4]), atof(m[5])
		if den == 0 {
			return 0, 0, false
		}
		v = num / den
	default:
		text := m[6]
		if thousandsRe.MatchString(text) {
			text = strings.ReplaceAll(text, ",", "")
		}
		v = atof(strings.ReplaceAll(text, ",", "."))
	}
	if v > maxQuantity {
		return 0, 0, false
	}
	return v, len(m[0]), true
}

func atof(s string) float64 {
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

// numberWords are the numbers that recipes write as words.
var numberWords = map[string]float64{
	"one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8,
	"nine": 9, "ten": 10, "eleven": 11, "twelve": 12, "half": 0.5,
}

// quantity reads the quantity at the start of s. For a range ("2-3",
// "2 to 3") it gives the smaller number and the text of the range. rest is
// the text after the quantity.
func quantity(s string) (v float64, rangeText, rest string, ok bool) {
	v, n, ok := number(s)
	if !ok {
		return 0, "", s, false
	}
	rest = s[n:]
	if sep := rangeRe.FindString(rest); sep != "" {
		if v2, n2, ok2 := number(rest[len(sep):]); ok2 && v2 > v {
			end := n + len(sep) + n2
			return v, strings.TrimSpace(s[:end]), s[end:], true
		}
	}
	return v, "", rest, true
}
