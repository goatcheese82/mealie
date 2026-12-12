package slug

import "testing"

func TestMake(t *testing.T) {
	cases := map[string]string{
		"Smith Family":      "smith-family",
		"  Crème Brûlée!! ": "creme-brulee",
		"a--b__c":           "a-b-c",
		"日本":                "fallback",
		"":                  "fallback",
		"Home 2":            "home-2",
	}
	for in, want := range cases {
		if got := Make(in, "fallback"); got != want {
			t.Errorf("Make(%q) = %q, want %q", in, got, want)
		}
	}
}
