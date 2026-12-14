package recipezip

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/catalog"
	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/store"
)

func ptr[T any](v T) *T { return &v }

func sample() Document {
	return Document{
		Format: Format, Version: Version, Name: "Pancakes", Slug: "pancakes", Description: "Thin ones.",
		PrepTime: "15 minutes", PrepSeconds: ptr(int32(900)), Servings: 4, YieldQuantity: 8, YieldText: "pancakes",
		SourceURL: "https://example.com/pancakes", Nutrition: map[string]string{"calories": "210"},
		Extras: map[string]any{"source": "grandma"}, Settings: &Settings{Public: true, ShowNutrition: true},
		Tags: []string{"Family"}, Categories: []string{"Breakfast"}, Tools: []string{"Frying pan"},
		Ingredients: []Ingredient{
			{ID: "a", Title: "Batter", Quantity: ptr(250.0), Unit: &Unit{Name: "gram", PluralName: "grams", Abbreviation: "g", UseAbbreviation: true}, Food: &Food{Name: "flour"}, Note: "sifted",
				Substitutions: []Substitution{{Food: &Food{Name: "spelt flour"}, Note: "use a little less"}}},
			{ID: "b", Note: "a pinch of salt", OriginalText: "a pinch of salt"},
			{ID: "c", Quantity: ptr(1.0), Recipe: &RecipeRef{Name: "Syrup", Slug: "syrup"}},
		},
		Instructions: []Instruction{{Title: "Batter", Text: "Mix.", DurationSeconds: ptr(int32(60)), Ingredients: []string{"a", "b"}}},
		Notes:        []Note{{Title: "Tip", Text: "Rest the batter."}},
		Assets:       []Asset{{Name: "Card", FileName: "card.pdf"}, {Name: "Second card", FileName: "card.pdf"}},
	}
}

func archive(t *testing.T, d Document, image []byte, assets ...[]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	var img io.Reader
	if image != nil {
		img = bytes.NewReader(image)
	}
	files := make([]io.Reader, len(assets))
	for i, a := range assets {
		files[i] = bytes.NewReader(a)
	}
	if err := Write(&buf, d, img, files); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestWriteAndOpen(t *testing.T) {
	d := sample()
	data := archive(t, d, []byte("RIFFxxxxWEBP"), []byte("first"), []byte("second"))
	ar, err := Open(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	want := d
	want.Image = "image.webp"
	want.Assets = []Asset{{Name: "Card", FileName: "card.pdf", File: "assets/01-card.pdf"}, {Name: "Second card", FileName: "card.pdf", File: "assets/02-card.pdf"}}
	if !reflect.DeepEqual(ar.Document, want) {
		a, _ := json.MarshalIndent(ar.Document, "", " ")
		b, _ := json.MarshalIndent(want, "", " ")
		t.Fatalf("document:\n%s\nwant:\n%s", a, b)
	}
	read := func(rc io.ReadCloser, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		b, err := io.ReadAll(rc)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if !ar.HasImage() || read(ar.Image()) != "RIFFxxxxWEBP" {
		t.Fatal("image")
	}
	if read(ar.Asset(0)) != "first" || read(ar.Asset(1)) != "second" {
		t.Fatal("assets")
	}
	if _, err := ar.Asset(2); err == nil {
		t.Fatal("asset 2 opened")
	}

	// Without files.
	data = archive(t, Document{Name: "Tea"}, nil)
	ar, err = Open(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if ar.HasImage() || ar.Document.Name != "Tea" || ar.Document.Format != Format || ar.Document.Version != Version {
		t.Fatalf("plain archive: %+v", ar.Document)
	}
}

// zipOf makes a zip file with these entries in this order.
func zipOf(t *testing.T, entries ...[2]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		f, err := zw.Create(e[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(f, e[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func openBytes(data []byte) (*Archive, error) { return Open(bytes.NewReader(data), int64(len(data))) }

func TestOpenRefuses(t *testing.T) {
	doc := `{"format":"mealie-recipe","version":1,"name":"Tea"}`
	many := make([][2]string, maxEntries+1)
	for i := range many {
		many[i] = [2]string{"f" + strings.Repeat("x", i%7) + string(rune('a'+i%26)) + uuid.NewString(), ""}
	}
	for _, tc := range []struct {
		name string
		data []byte
		want error
	}{
		{"not a zip", []byte("PK is not enough for a zip file, this is text"), ErrNotRecipe},
		{"empty", nil, ErrNotRecipe},
		{"no document", zipOf(t, [2]string{"readme.txt", "hello"}), ErrNotRecipe},
		{"document in a folder", zipOf(t, [2]string{"deep/recipe.txt", doc}), ErrNotRecipe},
		{"json that is not a recipe", zipOf(t, [2]string{"recipe.json", `{"name":"Tea"}`}), ErrNotRecipe},
		{"schema.org data", zipOf(t, [2]string{"recipe.json", `{"@context":"https://schema.org","@type":"Recipe","name":"Tea","slug":"tea","groupId":"g","recipeIngredient":[]}`}), ErrNotRecipe},
		{"no name", zipOf(t, [2]string{"recipe.json", `{"format":"mealie-recipe","version":1,"name":"  "}`}), ErrNotRecipe},
		{"newer", zipOf(t, [2]string{"recipe.json", `{"format":"mealie-recipe","version":2,"name":"Tea"}`}), ErrNewerVersion},
		{"too many entries", zipOf(t, append(many, [2]string{"recipe.json", doc})...), ErrTooLarge},
		{"document too large", zipOf(t, [2]string{"recipe.json", `{"format":"mealie-recipe","version":1,"name":"Tea","description":"` + strings.Repeat("a", MaxDocumentBytes) + `"}`}), ErrTooLarge},
	} {
		if _, err := openBytes(tc.data); !errors.Is(err, tc.want) {
			t.Errorf("%s: error %v, want %v", tc.name, err, tc.want)
		}
	}
	if _, err := Open(bytes.NewReader(nil), MaxArchiveBytes+1); !errors.Is(err, ErrTooLarge) {
		t.Errorf("large archive: %v", err)
	}
}

func TestOpenFilesOverTheLimit(t *testing.T) {
	// The picture is larger than the limit. The archive opens, and the
	// reader of the picture stops with an error.
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f, _ := zw.Create("recipe.json")
	_, _ = io.WriteString(f, `{"format":"mealie-recipe","version":1,"name":"Tea","image":"image.webp","assets":[{"name":"a","fileName":"a.txt","file":"assets/missing.txt"}]}`)
	f, _ = zw.Create("image.webp")
	chunk := make([]byte, 1<<20)
	for range maxImage>>20 + 1 {
		_, _ = f.Write(chunk)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	ar, err := openBytes(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	rc, err := ar.Image()
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	n, err := io.Copy(io.Discard, rc)
	if !errors.Is(err, ErrTooLarge) || n != maxImage {
		t.Fatalf("read %d bytes, error %v", n, err)
	}
	if _, err := ar.Asset(0); err == nil {
		t.Fatal("a missing asset opened")
	}
}

func TestOpenMealie3(t *testing.T) {
	for _, name := range []string{"mealie3_snake.json", "mealie3_camel.json"} {
		raw, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		// Mealie 3 writes <slug>.json and original.webp.
		ar, err := openBytes(zipOf(t, [2]string{"grandmas-pancakes.json", string(raw)}, [2]string{"original.webp", "RIFF"}))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		d := ar.Document
		if !ar.HasImage() {
			t.Errorf("%s: no image", name)
		}
		// The ids of the lines are the reference ids of the export.
		ids := []string{d.Ingredients[0].ID, d.Ingredients[1].ID, d.Ingredients[2].ID}
		for i := range d.Ingredients {
			if _, err := uuid.Parse(d.Ingredients[i].ID); err != nil {
				t.Errorf("%s: ingredient id %q", name, d.Ingredients[i].ID)
			}
			d.Ingredients[i].ID = ""
		}
		if !reflect.DeepEqual(d.Instructions[0].Ingredients, ids[:2]) {
			t.Errorf("%s: step ingredients %v, want %v", name, d.Instructions[0].Ingredients, ids[:2])
		}
		d.Instructions[0].Ingredients = nil
		want := Document{
			Format: Format, Version: Version, Name: "Grandma's Pancakes", Slug: "grandmas-pancakes",
			Description: "Thin pancakes, as grandma made them.",
			PrepTime:    "15 minutes", PerformTime: "20 minutes", TotalTime: "35 minutes",
			PrepSeconds: ptr(int32(900)), TotalSeconds: ptr(int32(2100)),
			Servings: 4, YieldQuantity: 8, YieldText: "pancakes", SourceURL: "https://example.com/pancakes",
			Nutrition: map[string]string{"calories": "210", "proteinContent": "7 g"}, Extras: map[string]any{"source": "grandma"},
			Settings: &Settings{Public: true, ShowNutrition: true, DisableComments: true},
			Tags:     []string{"Family", "Quick"}, Categories: []string{"Breakfast"}, Tools: []string{"Frying pan"},
			Ingredients: []Ingredient{
				{Title: "Batter", Quantity: ptr(250.0), Unit: &Unit{Name: "gram", PluralName: "grams", Abbreviation: "g", UseAbbreviation: true}, Food: &Food{Name: "flour"}, Note: "sifted", OriginalText: "250 g flour, sifted"},
				{Quantity: ptr(3.0), Food: &Food{Name: "egg", PluralName: "eggs"}},
				{Note: "a pinch of salt"},
			},
			Instructions: []Instruction{
				{Title: "Batter", Text: "Mix the flour and the eggs."},
				{Summary: "Fry", Text: "Fry each pancake for 2 minutes.", DurationSeconds: ptr(int32(120))},
			},
			Notes: []Note{{Title: "Tip", Text: "Rest the batter for 30 minutes."}},
		}
		if !reflect.DeepEqual(d, want) {
			a, _ := json.MarshalIndent(d, "", " ")
			b, _ := json.MarshalIndent(want, "", " ")
			t.Errorf("%s:\n%s\nwant:\n%s", name, a, b)
		}
	}
}

func TestIsDocument(t *testing.T) {
	snake, _ := os.ReadFile("testdata/mealie3_snake.json")
	for text, want := range map[string]bool{
		`{"format":"mealie-recipe","version":1,"name":"Tea"}`:    true,
		`  {"format":"mealie-recipe","version":99,"name":"Tea"}`: true,
		string(snake): true,
		`{"@context":"https://schema.org","@type":"Recipe","name":"Tea"}`:                     false,
		`{"name":"Tea","slug":"tea","recipeIngredient":[]}`:                                   false,
		`{"name":"Tea","slug":"tea","groupId":"g","recipeIngredient":"flour"}`:                false,
		`<html><script type="application/ld+json">{"format":"mealie-recipe"}</script></html>`: false,
		`[{"format":"mealie-recipe","version":1,"name":"Tea"}]`:                               false,
		``:  false,
		`{`: false,
	} {
		if got := IsDocument(text); got != want {
			t.Errorf("IsDocument(%.60q) = %v, want %v", text, got, want)
		}
	}
}

func TestIngredientText(t *testing.T) {
	gram := &Unit{Name: "gram", PluralName: "grams", Abbreviation: "g", UseAbbreviation: true}
	cup := &Unit{Name: "cup", PluralName: "cups"}
	for _, tc := range []struct {
		line Ingredient
		want string
	}{
		{Ingredient{OriginalText: " 2 cups flour ", Quantity: ptr(2.0), Unit: cup}, "2 cups flour"},
		{Ingredient{Quantity: ptr(250.0), Unit: gram, Food: &Food{Name: "flour"}, Note: "sifted"}, "250 g flour, sifted"},
		{Ingredient{Quantity: ptr(2.0), Unit: cup, Food: &Food{Name: "milk"}}, "2 cups milk"},
		{Ingredient{Quantity: ptr(1.0), Unit: cup, Food: &Food{Name: "milk"}}, "1 cup milk"},
		{Ingredient{Quantity: ptr(0.3333333), Unit: cup, Food: &Food{Name: "milk"}}, "0.333 cup milk"},
		{Ingredient{Quantity: ptr(3.0), Food: &Food{Name: "egg", PluralName: "eggs"}}, "3 eggs"},
		{Ingredient{Quantity: ptr(1.0), Food: &Food{Name: "egg", PluralName: "eggs"}}, "1 egg"},
		{Ingredient{Food: &Food{Name: "salt"}, Note: "to taste"}, "salt, to taste"},
		{Ingredient{Quantity: ptr(1.0), Recipe: &RecipeRef{Name: "Syrup"}}, "1 Syrup"},
		{Ingredient{Note: "a pinch of salt"}, "a pinch of salt"},
		{Ingredient{}, ""},
	} {
		if got := tc.line.Text(); got != tc.want {
			t.Errorf("Text() = %q, want %q", got, tc.want)
		}
	}
}

func TestClip(t *testing.T) {
	for _, tc := range []struct {
		in   string
		max  int
		want string
	}{
		{"  soup  ", 10, "soup"}, {"soup", 2, "so"}, {"ééé", 3, "é"}, {"a\x00b", 5, "ab"}, {"ab  cd", 3, "ab"},
	} {
		if got := clip(tc.in, tc.max); got != tc.want {
			t.Errorf("clip(%q, %d) = %q, want %q", tc.in, tc.max, got, tc.want)
		}
	}
}

func TestFromRecipe(t *testing.T) {
	foodID, lineID := uuid.New(), uuid.New()
	r := recipes.Recipe{
		Summary: recipes.Summary{
			Recipe: store.Recipe{
				Name: "Pancakes", Slug: "pancakes", PrepTime: "15 minutes", PrepSeconds: ptr(int32(900)), Servings: 4,
				SourceUrl: "https://example.com", Nutrition: []byte(`{"calories":"210"}`), Extras: []byte(`{"k":1}`), IsPublic: true, Locked: true,
			},
			Tags: []recipes.Ref{{Name: "Family"}}, Categories: []recipes.Ref{{Name: "Breakfast"}}, Tools: []recipes.Ref{{Name: "Pan"}},
		},
		Ingredients: []recipes.Ingredient{{
			ID: lineID, Quantity: ptr(2.0), Unit: &recipes.Unit{Name: "cup", PluralName: "cups", Fraction: true},
			Food: &recipes.Food{Name: "flour"}, Note: "sifted", Recipe: &recipes.Ref{Name: "Syrup", Slug: "syrup"},
			Substitutions: []catalog.Substitution{{FoodID: &foodID, FoodName: "spelt"}, {Note: "or none"}},
		}},
		Instructions: []recipes.Instruction{{Text: "Mix.", IngredientIDs: []uuid.UUID{lineID}}},
		Notes:        []recipes.Note{{Title: "Tip", Text: "Rest."}},
	}
	got := FromRecipe(r)
	want := Document{
		Format: Format, Version: Version, Name: "Pancakes", Slug: "pancakes", PrepTime: "15 minutes", PrepSeconds: ptr(int32(900)),
		Servings: 4, SourceURL: "https://example.com", Nutrition: map[string]string{"calories": "210"}, Extras: map[string]any{"k": 1.0},
		Settings: &Settings{Public: true, Locked: true}, Tags: []string{"Family"}, Categories: []string{"Breakfast"}, Tools: []string{"Pan"},
		Ingredients: []Ingredient{{
			ID: lineID.String(), Quantity: ptr(2.0), Unit: &Unit{Name: "cup", PluralName: "cups", Fraction: true}, Food: &Food{Name: "flour"},
			Note: "sifted", Recipe: &RecipeRef{Name: "Syrup", Slug: "syrup"},
			Substitutions: []Substitution{{Food: &Food{Name: "spelt"}}, {Note: "or none"}},
		}},
		Instructions: []Instruction{{Text: "Mix.", Ingredients: []string{lineID.String()}}},
		Notes:        []Note{{Title: "Tip", Text: "Rest."}},
	}
	if !reflect.DeepEqual(got, want) {
		a, _ := json.MarshalIndent(got, "", " ")
		b, _ := json.MarshalIndent(want, "", " ")
		t.Fatalf("document:\n%s\nwant:\n%s", a, b)
	}
}

func FuzzParseDocument(f *testing.F) {
	snake, _ := os.ReadFile("testdata/mealie3_snake.json")
	f.Add(snake)
	f.Add([]byte(`{"format":"mealie-recipe","version":1,"name":"Tea","ingredients":[{"quantity":1e308}]}`))
	f.Add([]byte(`{"slug":"a","group_id":1,"name":"n","recipe_ingredient":[{"quantity":"x","unit":3,"food":[]}],"settings":7}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		d, err := ParseDocument(data)
		if err == nil && strings.TrimSpace(d.Name) == "" {
			t.Fatal("a document without a name")
		}
		for _, line := range d.Ingredients {
			_ = line.Text()
		}
	})
}
