package scrape

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/goatcheese82/mealie/server/internal/recipes"
)

const soupPage = `<!DOCTYPE html><html lang="en"><head><title>Soup page</title>
<meta property="og:site_name" content="Example Kitchen">
<script type="application/ld+json">{"@context":"https://schema.org","@type":"Recipe",
"name":"Tomato  Soup &amp; Bread","description":"A <b>warm</b> soup.",
"image":["/img/soup.jpg","https://example.test/b.jpg"],"recipeYield":"4 servings",
"prepTime":"PT15M","cookTime":"PT1H","totalTime":"PT1H15M",
"recipeIngredient":["2 cups tomatoes","1 tbsp  olive oil"," ","salt"],
"recipeInstructions":[
 {"@type":"HowToSection","name":"Soup","itemListElement":[
   {"@type":"HowToStep","text":"Chop the tomatoes."},{"@type":"HowToStep","text":"Cook 20 minutes."}]},
 {"@type":"HowToSection","name":"Serve","itemListElement":[
   {"@type":"HowToStep","text":"Serve with bread."},{"@type":"HowToTip","text":"Use ripe tomatoes."}]}],
"nutrition":{"@type":"NutritionInformation","calories":"250 kcal","fatContent":"10 g","servingSize":"1 bowl"},
"keywords":"soup, quick, Dinner, SOUP","recipeCategory":["Dinner","soup"]}</script></head><body></body></html>`

func texts[T any](list []T, text func(T) string) []string {
	out := []string{}
	for _, x := range list {
		out = append(out, text(x))
	}
	return out
}

func eq(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got %#v\nwant %#v", what, got, want)
	}
}

func TestParse(t *testing.T) {
	d, err := Parse([]byte(soupPage), "https://example.test/recipes/soup?x=1")
	if err != nil {
		t.Fatal(err)
	}
	r := d.Recipe
	eq(t, "name", r.Name, "Tomato Soup & Bread")
	eq(t, "description", r.Description, "A warm soup.")
	eq(t, "source", r.SourceURL, "https://example.test/recipes/soup?x=1")
	eq(t, "image", d.ImageURL, "https://example.test/img/soup.jpg")
	eq(t, "servings", []float64{r.Servings, r.YieldQuantity}, []float64{4, 0})
	eq(t, "yield text", r.YieldText, "")
	eq(t, "times", []int32{*r.PrepSeconds, *r.PerformSeconds, *r.TotalSeconds}, []int32{900, 3600, 4500})
	eq(t, "time texts", []string{r.PrepTime, r.PerformTime, r.TotalTime}, []string{"", "", ""})
	// servingSize is not a field that a recipe keeps.
	eq(t, "nutrition", r.Nutrition, map[string]string{"calories": "250 kcal", "fatContent": "10 g"})
	eq(t, "ingredients", texts(r.Ingredients, func(i recipes.IngredientInput) string { return i.Title + "|" + i.Note + "|" + i.OriginalText }),
		[]string{"|2 cups tomatoes|2 cups tomatoes", "|1 tbsp olive oil|1 tbsp olive oil", "|salt|salt"})
	for _, i := range r.Ingredients {
		if i.Quantity != nil || i.UnitID != nil || i.FoodID != nil {
			t.Errorf("an imported line is not split: %+v", i)
		}
	}
	eq(t, "steps", texts(r.Instructions, func(s recipes.InstructionInput) string { return s.Title + "|" + s.Summary + "|" + s.Text }),
		[]string{"Soup||Chop the tomatoes.", "||Cook 20 minutes.", "Serve||Serve with bread."})
	eq(t, "notes", texts(r.Notes, func(n recipes.NoteInput) string { return n.Title + "|" + n.Text }), []string{"|Use ripe tomatoes."})
	eq(t, "tags", d.Tags, []string{"Soup", "Quick", "Dinner"})
	eq(t, "categories", d.Categories, []string{"Dinner", "Soup"})
	eq(t, "tools", d.Tools, []string{})
	if d.Stub || len(r.TagIDs)+len(r.CategoryIDs)+len(r.ToolIDs) != 0 {
		t.Errorf("stub %v, ids %v %v %v", d.Stub, r.TagIDs, r.CategoryIDs, r.ToolIDs)
	}
}

func TestParseOtherPages(t *testing.T) {
	t.Run("microdata", func(t *testing.T) {
		page := `<html><body><div itemscope itemtype="https://schema.org/Recipe"><h1 itemprop="name">Toast</h1>
			<span itemprop="recipeYield">Makes 2 slices</span>
			<ul><li itemprop="recipeIngredient">2 slices bread</li><li itemprop="recipeIngredient">butter</li></ul>
			<div itemprop="recipeInstructions">Toast the bread. Spread the butter.</div></div></body></html>`
		d, err := Parse([]byte(page), "")
		if err != nil {
			t.Fatal(err)
		}
		eq(t, "name", d.Recipe.Name, "Toast")
		eq(t, "yield", []any{d.Recipe.Servings, d.Recipe.YieldQuantity, d.Recipe.YieldText}, []any{0.0, 2.0, "slices"})
		eq(t, "ingredients", len(d.Recipe.Ingredients), 2)
		if len(d.Recipe.Instructions) == 0 || d.Stub || d.Recipe.SourceURL != "" || d.ImageURL != "" {
			t.Errorf("draft: %+v", d)
		}
	})

	t.Run("a page with a title only is a stub", func(t *testing.T) {
		page := `<html><head><meta property="og:title" content="A nice page"><meta property="og:description" content="About things">
			<meta property="og:image" content="https://cdn.example.test/og.jpg"></head><body><p>hello</p></body></html>`
		d, err := Parse([]byte(page), "https://www.example.test/x")
		if err != nil {
			t.Fatal(err)
		}
		if !d.Stub || d.Recipe.Name != "A nice page" || d.Recipe.Description != "About things" || d.ImageURL != "https://cdn.example.test/og.jpg" {
			t.Errorf("draft: %+v", d)
		}
		if d.Recipe.Ingredients == nil || d.Recipe.Instructions == nil || d.Recipe.Notes == nil {
			t.Error("the lists must be empty, not nil")
		}
	})

	t.Run("no recipe", func(t *testing.T) {
		for _, page := range []string{"", "<html><body>nothing</body></html>", "not html at all", "\x00\xff\xfe"} {
			if _, err := Parse([]byte(page), "https://example.test/x"); !errors.Is(err, ErrNoRecipe) {
				t.Errorf("%q: err = %v, want ErrNoRecipe", page, err)
			}
		}
	})

	t.Run("no name", func(t *testing.T) {
		page := `<script type="application/ld+json">{"@type":"Recipe","recipeIngredient":["salt"],"recipeInstructions":"Add salt."}</script>`
		d, err := Parse([]byte(page), "https://www.example.test/x")
		if err != nil || d.Recipe.Name != "Recipe from example.test" {
			t.Errorf("with an address: %v %q", err, d.Recipe.Name)
		}
		d, err = Parse([]byte(page), "")
		if err != nil || d.Recipe.Name != "Untitled recipe" {
			t.Errorf("without an address: %v %q", err, d.Recipe.Name)
		}
	})

	t.Run("an address that is not one still reads the page", func(t *testing.T) {
		d, err := Parse([]byte(soupPage), "not an address ::")
		if err != nil || d.Recipe.Name != "Tomato Soup & Bread" {
			t.Fatalf("%v %q", err, d.Recipe.Name)
		}
	})

	t.Run("long texts are cut to what a recipe can hold", func(t *testing.T) {
		long := strings.Repeat("é", 3000)
		page := `<script type="application/ld+json">{"@type":"Recipe","name":"` + long + `","recipeIngredient":["` + long + `"],"recipeInstructions":"Mix.","recipeYield":"3 ` + long + `","keywords":"` + long + `,ok"}</script>`
		d, err := Parse([]byte(page), "")
		if err != nil {
			t.Fatal(err)
		}
		eq(t, "name", len([]rune(d.Recipe.Name)), maxName)
		eq(t, "line", len([]rune(d.Recipe.Ingredients[0].Note)), maxLine)
		_, quantity, text := parseYield("3 " + long)
		eq(t, "yield", []int{int(quantity), len([]rune(text))}, []int{3, maxYieldText})
		eq(t, "tags", d.Tags, []string{"Ok"})
	})
}

func TestParseYield(t *testing.T) {
	for text, want := range map[string][3]any{
		"":                     {0.0, 0.0, ""},
		"4":                    {4.0, 0.0, ""},
		"4 servings":           {4.0, 0.0, ""},
		"1 serving":            {1.0, 0.0, ""},
		"Serves 6":             {6.0, 0.0, ""},
		"serves: 6 people":     {6.0, 0.0, ""},
		"6-8 servings":         {6.0, 0.0, ""},
		"6 to 8 servings":      {6.0, 0.0, ""},
		"4 Portionen":          {4.0, 0.0, ""},
		"24 cookies":           {0.0, 24.0, "cookies"},
		"Makes 24 cookies":     {0.0, 24.0, "cookies"},
		"1,5 liters":           {0.0, 1.5, "liters"},
		"2.5 dozen":            {0.0, 2.5, "dozen"},
		"1 loaf (12 slices)":   {0.0, 1.0, "loaf (12 slices)"},
		"one loaf":             {0.0, 0.0, "one loaf"},
		"a few":                {0.0, 0.0, "a few"},
		"0 servings":           {0.0, 0.0, "0 servings"},
		"  12   large  rolls ": {0.0, 12.0, "large rolls"},
	} {
		s, q, rest := parseYield(text)
		if got := [3]any{s, q, rest}; got != want {
			t.Errorf("parseYield(%q) = %v, want %v", text, got, want)
		}
	}
}

func TestNames(t *testing.T) {
	got := names([]string{" quick  dinner ", "Quick Dinner", "BBQ", "crème brûlée", "iPhone food", "", "30-minute meals", strings.Repeat("x", 129)})
	eq(t, "names", got, []string{"Quick Dinner", "BBQ", "Crème Brûlée", "iPhone food", "30-Minute Meals"})
	many := []string{}
	for i := 0; i < 50; i++ {
		many = append(many, "tag "+string(rune('a'+i%26))+string(rune('a'+i/26)))
	}
	eq(t, "count", len(names(many)), maxOrganizers)
}

func TestFindURL(t *testing.T) {
	for text, want := range map[string]string{
		"https://example.com/soup":                          "https://example.com/soup",
		"  HTTP://Example.com/Soup?a=1#top ":                "http://Example.com/Soup?a=1#top",
		"Tomato soup - https://example.com/soup":            "https://example.com/soup",
		"Look at this: https://example.com/soup. Good, no?": "https://example.com/soup",
		"(https://example.com/soup)":                        "https://example.com/soup",
		"www.example.com/soup":                              "https://www.example.com/soup",
		"see www.example.com/soup for it":                   "https://www.example.com/soup",
		"example.com/soup":                                  "https://example.com/soup",
		"example.com":                                       "https://example.com",
		"https://example.com/a https://example.com/b":       "https://example.com/a",
		"https://example.com/sök?q=köttbullar":              "https://example.com/s%C3%B6k?q=köttbullar",
		"<a href=\"https://example.com/soup\">soup</a>":     "https://example.com/soup",
		"https://example.com:8443/soup":                     "https://example.com:8443/soup",
		"https://user@example.com/soup":                     "https://user@example.com/soup",
		"http://[::1]/x":                                    "http://[::1]/x",
		"https://xn--kchen-kva.example/rezept":              "https://xn--kchen-kva.example/rezept",
	} {
		got, err := FindURL(text)
		if err != nil || got != want {
			t.Errorf("FindURL(%q) = %q, %v; want %q", text, got, err, want)
		}
	}
	for _, text := range []string{"", "   ", "tomato soup", "ftp://example.com/soup", "javascript:alert(1)", "file:///etc/passwd", "https://", "soup.", "a b.com", "https://" + strings.Repeat("a", 3000) + ".com"} {
		if got, err := FindURL(text); !errors.Is(err, ErrBadURL) {
			t.Errorf("FindURL(%q) = %q, %v; want ErrBadURL", text, got, err)
		}
	}
}

func TestPage(t *testing.T) {
	json := `{"@type":"Recipe","name":"Soup </script><script>alert(1)</script>","recipeIngredient":["salt"],"recipeInstructions":"Mix."}`
	page := string(Page("  " + json + "\n"))
	if strings.Count(page, "</script>") != 1 || !strings.Contains(page, `application/ld+json`) {
		t.Fatalf("page: %s", page)
	}
	d, err := Parse([]byte(page), "")
	if err != nil || d.Recipe.Name != "Soup </script><script>alert(1)</script>" && !strings.HasPrefix(d.Recipe.Name, "Soup") {
		t.Fatalf("parse: %v %q", err, d.Recipe.Name)
	}
	// A list of things is JSON too.
	if !strings.Contains(string(Page(`[`+json+`]`)), "ld+json") {
		t.Error("a JSON list was not put in a page")
	}
	// HTML and broken JSON stay as they are.
	for _, text := range []string{"<html><body>x</body></html>", `{"name": "Soup"`, "{not json}"} {
		if got := string(Page(text)); got != text {
			t.Errorf("Page(%q) = %q", text, got)
		}
	}
}
