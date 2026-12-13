package recipes

import "testing"

func TestParseDuration(t *testing.T) {
	tests := map[string]int32{
		"1 hour 30 minutes":     5400,
		"1 Hour, 30 Minutes":    5400,
		"1 hour and 30 minutes": 5400,
		"1h 30m":                5400,
		"1h30m":                 5400,
		"1 hr 5 mins":           3900,
		"1.5 hours":             5400,
		"90":                    5400,
		"90 min.":               5400,
		"45 seconds":            45,
		"2 days":                172800,
		"1 day 2 hours":         93600,
		"1:30":                  5400,
		"0:45":                  2700,
		"PT1H30M":               5400,
		"pt45m":                 2700,
		"P1DT2H":                93600,
		"PT90S":                 90,
		"  20 minutes  ":        1200,
	}
	for in, want := range tests {
		got := ParseDuration(in)
		if got == nil || *got != want {
			t.Errorf("%q: got %v, want %d", in, deref(got), want)
		}
	}
	for _, in := range []string{
		"", "overnight", "2-3 hours", "about 1 hour", "30 minutes 1 hour", "1 hour 1 hour", "0", "PT", "P",
		"P1Y", "1 fortnight", "minutes", "1:75", "99999999999 hours", "1 hour plus resting",
	} {
		if got := ParseDuration(in); got != nil {
			t.Errorf("%q: got %d, want nil", in, *got)
		}
	}
}

func deref(p *int32) any {
	if p == nil {
		return nil
	}
	return *p
}
