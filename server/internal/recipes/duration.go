package recipes

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// maxSeconds is the largest value the integer columns hold.
const maxSeconds = math.MaxInt32

var (
	isoDuration = regexp.MustCompile(`^P(?:(\d+(?:\.\d+)?)W)?(?:(\d+(?:\.\d+)?)D)?(?:T(?:(\d+(?:\.\d+)?)H)?(?:(\d+(?:\.\d+)?)M)?(?:(\d+(?:\.\d+)?)S)?)?$`)
	clockTime   = regexp.MustCompile(`^(\d{1,3}):([0-5]\d)$`)
	bareNumber  = regexp.MustCompile(`^\d+(?:\.\d+)?$`)
	wordPart    = regexp.MustCompile(`^(\d+(?:\.\d+)?)\s*([a-z]+)\.?\s*(?:,|and\s)?\s*`)
)

// unitSeconds maps the unit words a cook can write to seconds.
var unitSeconds = map[string]float64{
	"d": 86400, "day": 86400, "days": 86400,
	"h": 3600, "hr": 3600, "hrs": 3600, "hour": 3600, "hours": 3600,
	"m": 60, "min": 60, "mins": 60, "minute": 60, "minutes": 60,
	"s": 1, "sec": 1, "secs": 1, "second": 1, "seconds": 1,
}

// ParseDuration reads a time such as "1 hour 30 minutes", "1h 30m", "90",
// "1:30" or "PT1H30M" and returns it in seconds. A number without a unit
// is minutes. It returns nil when the whole text is not clearly one
// duration, for example "overnight" or "2-3 hours".
func ParseDuration(text string) *int32 {
	s := strings.ToLower(strings.TrimSpace(text))
	if s == "" {
		return nil
	}
	if bareNumber.MatchString(s) {
		n, _ := strconv.ParseFloat(s, 64)
		return seconds(n * 60)
	}
	if m := clockTime.FindStringSubmatch(s); m != nil {
		h, _ := strconv.ParseFloat(m[1], 64)
		min, _ := strconv.ParseFloat(m[2], 64)
		return seconds(h*3600 + min*60)
	}
	if s[0] == 'p' {
		m := isoDuration.FindStringSubmatch(strings.ToUpper(s))
		if m == nil || strings.HasSuffix(s, "t") {
			return nil
		}
		total, found := 0.0, false
		for i, size := range []float64{604800, 86400, 3600, 60, 1} {
			if m[i+1] != "" {
				n, _ := strconv.ParseFloat(m[i+1], 64)
				total += n * size
				found = true
			}
		}
		if !found {
			return nil
		}
		return seconds(total)
	}
	// Words: each part is a number and a unit, and the units get smaller.
	total, last := 0.0, math.Inf(1)
	for s != "" {
		m := wordPart.FindStringSubmatch(s)
		if m == nil {
			return nil
		}
		size, ok := unitSeconds[m[2]]
		if !ok || size >= last {
			return nil
		}
		n, _ := strconv.ParseFloat(m[1], 64)
		total += n * size
		last = size
		s = s[len(m[0]):]
	}
	return seconds(total)
}

// seconds rounds to whole seconds. Zero and values too large to store give nil.
func seconds(n float64) *int32 {
	n = math.Round(n)
	if n <= 0 || n > maxSeconds {
		return nil
	}
	out := int32(n)
	return &out
}
