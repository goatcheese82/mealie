package mealieimport

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestRewrite(t *testing.T) {
	recipe := uuid.MustParse("5d944080-53f3-425b-aece-b50960f73c6f")
	asset := uuid.MustParse("01a26ca3-1b90-7828-b4ed-cf8d5efe87f4")
	spaced := uuid.MustParse("01a26ca3-1b90-7828-b4ed-cf8d5efe87f5")
	b := &builder{p: &Plan{}, tallies: map[string]int{}, assets: map[assetKey]uuid.UUID{
		{recipe: recipe, fileName: "step-photo.png"}: asset,
		{recipe: recipe, fileName: "my photo.png"}:   spaced,
	}}
	newURL := "/api/v1/recipes/5d944080-53f3-425b-aece-b50960f73c6f/assets/01a26ca3-1b90-7828-b4ed-cf8d5efe87f4"
	cases := []struct{ name, in, want string }{
		{"plain text", "Mix <b>well</b>.", "Mix <b>well</b>."},
		{"Mealie step image",
			"Season.\n\n<img src=\"/api/media/recipes/5d944080-53f3-425b-aece-b50960f73c6f/assets/step-photo.png\" height=\"100%\" width=\"100%\"/>",
			"Season.\n\n![](" + newURL + ")"},
		{"id without hyphens and a site in front",
			`<img width="50%" src='https://mealie.example.com/api/media/recipes/5d94408053f3425baeceb50960f73c6f/assets/step-photo.png'>`,
			"![](" + newURL + ")"},
		{"Markdown image", "![photo](/api/media/recipes/5d944080-53f3-425b-aece-b50960f73c6f/assets/step-photo.png)", "![photo](" + newURL + ")"},
		{"file name with an escaped space",
			`<img src="/api/media/recipes/5d944080-53f3-425b-aece-b50960f73c6f/assets/my%20photo.png">`,
			"![](/api/v1/recipes/5d944080-53f3-425b-aece-b50960f73c6f/assets/" + spaced.String() + ")"},
		{"file name with a space",
			`<img src="/api/media/recipes/5d944080-53f3-425b-aece-b50960f73c6f/assets/my photo.png">`,
			"![](/api/v1/recipes/5d944080-53f3-425b-aece-b50960f73c6f/assets/" + spaced.String() + ")"},
		{"image of another site", `See <IMG SRC="https://example.com/a b.png" alt="x"> here`, "See ![](<https://example.com/a b.png>) here"},
		{"image without an address", `a <img alt="x" src=""> b`, "a  b"},
	}
	for _, c := range cases {
		if got := b.rewrite(c.in); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}

	missing := `<img src="/api/media/recipes/5d944080-53f3-425b-aece-b50960f73c6f/assets/gone.png">`
	if got := b.rewrite(missing); !strings.Contains(got, "/api/media/recipes/") {
		t.Errorf("a file that is not in the backup: %q", got)
	}
	if len(b.tallyOrder) != 1 || b.tallies[b.tallyOrder[0]] != 1 {
		t.Errorf("tallies: %v", b.tallies)
	}
}
