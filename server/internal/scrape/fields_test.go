package scrape

import (
	"strings"
	"testing"
)

func TestFieldsDraft(t *testing.T) {
	d := Fields{
		Name: "  Grandma's\n pancakes ", Description: " Thin ones. ", Yield: "makes 12 pancakes",
		PrepTime: "PT15M", PerformTime: "20 minutes", TotalTime: "overnight",
		Ingredients:  []TextLine{{Title: "Batter", Text: " 250 g   flour "}, {Text: ""}, {Text: "3 eggs"}},
		Instructions: []TextLine{{Title: "First", Text: "Mix.\nRest."}, {Text: "  "}, {Text: "Fry."}},
		Notes:        []TextLine{{Title: "Tip", Text: "Good with jam."}, {Text: ""}},
		Nutrition:    map[string]string{"calories": " 250 ", "proteinContent": "8 g", "unknown": "x", "fatContent": ""},
		SourceURL:    "https://example.com/pancakes", ImageURL: "https://example.com/p.jpg",
	}.Draft()
	r := d.Recipe
	if r.Name != "Grandma's pancakes" || r.Description != "Thin ones." || r.SourceURL != "https://example.com/pancakes" || d.ImageURL != "https://example.com/p.jpg" || d.Stub {
		t.Fatalf("draft: %+v", d)
	}
	if r.YieldQuantity != 12 || r.YieldText != "pancakes" || r.Servings != 0 {
		t.Errorf("yield: %v %q, servings %v", r.YieldQuantity, r.YieldText, r.Servings)
	}
	// An ISO duration becomes seconds. Other text stays, with seconds when it is clearly one duration.
	if r.PrepTime != "" || r.PrepSeconds == nil || *r.PrepSeconds != 900 {
		t.Errorf("prep: %q %v", r.PrepTime, r.PrepSeconds)
	}
	if r.PerformTime != "20 minutes" || r.PerformSeconds == nil || *r.PerformSeconds != 1200 {
		t.Errorf("perform: %q %v", r.PerformTime, r.PerformSeconds)
	}
	if r.TotalTime != "overnight" || r.TotalSeconds != nil {
		t.Errorf("total: %q %v", r.TotalTime, r.TotalSeconds)
	}
	if len(r.Ingredients) != 2 || r.Ingredients[0].Title != "Batter" || r.Ingredients[0].Note != "250 g flour" || r.Ingredients[0].OriginalText != "250 g flour" || r.Ingredients[1].Title != "" {
		t.Errorf("ingredients: %+v", r.Ingredients)
	}
	if len(r.Instructions) != 2 || r.Instructions[0].Title != "First" || r.Instructions[0].Text != "Mix.\nRest." {
		t.Errorf("steps: %+v", r.Instructions)
	}
	if len(r.Notes) != 1 || r.Notes[0].Title != "Tip" {
		t.Errorf("notes: %+v", r.Notes)
	}
	if len(r.Nutrition) != 2 || r.Nutrition["calories"] != "250" || r.Nutrition["proteinContent"] != "8 g" {
		t.Errorf("nutrition: %v", r.Nutrition)
	}
	if d.Tags == nil || d.Categories == nil || d.Tools == nil {
		t.Error("the lists of names must not be nil")
	}
}

func TestFieldsDraftLimits(t *testing.T) {
	many := make([]TextLine, maxIngredients+20)
	for i := range many {
		many[i] = TextLine{Title: strings.Repeat("t", maxHeading+10), Text: strings.Repeat("é", maxLine+10)}
	}
	d := Fields{
		Name: strings.Repeat("n", maxName+10), Ingredients: many, Instructions: many, Notes: many,
		TotalTime: strings.Repeat("a very long time ", 10),
		SourceURL: "javascript:alert(1)", ImageURL: "/relative.jpg",
	}.Draft()
	r := d.Recipe
	if len(r.Name) != maxName || len(r.Ingredients) != maxIngredients || len(r.Instructions) != maxSteps || len(r.Notes) != maxNotes {
		t.Fatalf("name %d, ingredients %d, steps %d, notes %d", len(r.Name), len(r.Ingredients), len(r.Instructions), len(r.Notes))
	}
	if n := len([]rune(r.Ingredients[0].Note)); n != maxLine {
		t.Errorf("an ingredient line has %d characters", n)
	}
	if len(r.Ingredients[0].Title) != maxHeading || len([]rune(r.TotalTime)) > maxTimeText {
		t.Errorf("title %d, time %q", len(r.Ingredients[0].Title), r.TotalTime)
	}
	// An address that is not a web address is dropped.
	if r.SourceURL != "" || d.ImageURL != "" {
		t.Errorf("source %q, image %q", r.SourceURL, d.ImageURL)
	}
	if empty := (Fields{}).Draft(); !empty.Stub || empty.Recipe.Name != "" {
		t.Errorf("an empty draft: %+v", empty)
	}
}
