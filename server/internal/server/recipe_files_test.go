package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
)

type fileImport struct {
	Recipe   fileRecipe
	Warnings []string
}

type fileRecipe struct {
	ID, Name, Slug, Description string
	PrepTime, TotalTime         string
	PrepSeconds, TotalSeconds   *int32
	Servings, YieldQuantity     float64
	YieldText, SourceURL        string
	Image                       *struct{ Original string }
	Tags, Categories, Tools     []recipeRef
	Nutrition                   map[string]string
	Extras                      map[string]any
	Settings                    struct{ Public, ShowNutrition, Locked, DisableComments bool }
	Ingredients                 []struct {
		ID, Title, Note, OriginalText string
		Quantity                      *float64
		Unit                          *struct{ ID, Name, PluralName, Abbreviation string }
		Food                          *struct{ ID, Name, PluralName string }
		Recipe                        *recipeRef
		Substitutions                 []struct {
			Food *struct{ ID, Name string }
			Note string
		}
	}
	Instructions []struct {
		Title, Summary, Text string
		DurationSeconds      *int32
		IngredientIDs        []string
	}
	Notes  []struct{ Title, Text string }
	Assets []struct{ Name, FileName, URL string }
}

// unzip gives the files of a zip archive by name.
func unzip(t *testing.T, data []byte) map[string][]byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("not a zip file: %v", err)
	}
	out := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		out[f.Name], _ = io.ReadAll(rc)
		rc.Close()
	}
	return out
}

// zipFiles makes a zip archive.
func zipFiles(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range files {
		f, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.Write(data)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestRecipeFiles(t *testing.T) {
	e := newEnv(t, true)
	admin, _ := e.setup(t, "ben")
	ann, _ := e.join(t, admin, "ann") // cannot edit reference data
	eve := newClient(t, e.url)        // another group, as another server would be
	eve.want(201, "POST", "/api/v1/auth/register", account("eve"), nil)
	anon := newClient(t, e.url)
	_, vipsErr := exec.LookPath("vipsthumbnail")
	hasVips := vipsErr == nil
	if !hasVips && os.Getenv("MEALIE_REQUIRE_VIPS") != "" {
		t.Fatal("vipsthumbnail is not installed")
	}

	create := func(c *client, path string, body obj) string {
		t.Helper()
		var out struct{ ID string }
		c.want(201, "POST", path, body, &out)
		return out.ID
	}
	count := func(c *client, path string) int {
		t.Helper()
		var out struct{ Items []struct{ ID string } }
		c.want(200, "GET", path, nil, &out)
		return len(out.Items)
	}
	gram := create(admin, "/api/v1/units", obj{"name": "gram", "pluralName": "grams", "abbreviation": "g", "useAbbreviation": true, "fraction": false})
	spelt := create(admin, "/api/v1/foods", obj{"name": "spelt flour"})
	flour := create(admin, "/api/v1/foods", obj{"name": "flour"})
	egg := create(admin, "/api/v1/foods", obj{"name": "egg", "pluralName": "eggs"})
	family := create(admin, "/api/v1/tags", obj{"name": "Family"})
	breakfast := create(admin, "/api/v1/categories", obj{"name": "Breakfast"})
	pan := create(admin, "/api/v1/tools", obj{"name": "Frying pan"})
	syrup := create(admin, "/api/v1/recipes", obj{"name": "Syrup"})

	const lineFlour, lineEgg = "018f0000-0000-7000-8000-000000000001", "018f0000-0000-7000-8000-000000000002"
	var pancakes fileRecipe
	admin.want(201, "POST", "/api/v1/recipes", obj{
		"name": "Pancakes", "description": "Thin ones.", "prepTime": "15 minutes", "totalTime": "35 minutes",
		"servings": 4, "yieldQuantity": 8, "yieldText": "pancakes", "sourceUrl": "https://example.com/pancakes",
		"nutrition": obj{"calories": "210"}, "extras": obj{"source": "grandma"},
		"settings": obj{"public": true, "showNutrition": true, "showAssets": false, "landscapeView": false, "disableComments": true, "locked": false},
		"tagIds":   []string{family}, "categoryIds": []string{breakfast}, "toolIds": []string{pan},
		"ingredients": []obj{
			{"id": lineFlour, "title": "Batter", "quantity": 250, "unitId": gram, "foodId": flour, "note": "sifted", "originalText": "250 g flour, sifted",
				"substitutions": []obj{{"foodId": spelt, "note": "a little less"}, {"note": "or a gluten-free mix"}}},
			{"id": lineEgg, "quantity": 3, "foodId": egg},
			{"note": "a pinch of salt"},
			{"quantity": 1, "recipeId": syrup},
		},
		"instructions": []obj{
			{"title": "Batter", "text": "Mix the flour and the eggs.", "ingredientIds": []string{lineFlour, lineEgg}},
			{"summary": "Fry", "text": "Fry each pancake.", "durationSeconds": 120},
		},
		"notes": []obj{{"title": "Tip", "text": "Rest the batter."}},
	}, &pancakes)
	base := "/api/v1/recipes/" + pancakes.ID
	card := []byte("%PDF-1.7 the card")
	if got := admin.upload("POST", base+"/assets", map[string]string{"name": "Recipe card"}, "card.pdf", card, nil); got != 201 {
		t.Fatalf("asset: %d", got)
	}
	if hasVips {
		if got := admin.upload("PUT", base+"/image", nil, "pancakes.jpg", testJPEG(t, 300, 200), nil); got != 200 {
			t.Fatalf("image: %d", got)
		}
	}

	var archive []byte
	t.Run("export", func(t *testing.T) {
		res, data := admin.fetch(base+"/export/recipe.zip", nil)
		if res.StatusCode != 200 || res.Header.Get("Content-Type") != "application/zip" ||
			res.Header.Get("Content-Disposition") != `attachment; filename=pancakes.zip` || res.Header.Get("Cache-Control") != "private, no-store" {
			t.Fatalf("export: %d %v", res.StatusCode, res.Header)
		}
		archive = data
		files := unzip(t, data)
		if string(files["assets/01-card.pdf"]) != string(card) {
			t.Fatalf("files: %v", len(files))
		}
		if _, ok := files["image.webp"]; ok != hasVips {
			t.Fatalf("image in the archive: %v", ok)
		}
		var doc struct {
			Format      string
			Version     int
			Name, Image string
			Tags        []string
			Ingredients []struct {
				ID     string
				Unit   *struct{ Name, Abbreviation string }
				Food   *struct{ Name string }
				Recipe *struct{ Name, Slug string }
			}
			Assets []struct{ Name, FileName, File string }
		}
		if err := json.Unmarshal(files["recipe.json"], &doc); err != nil {
			t.Fatal(err)
		}
		if doc.Format != "mealie-recipe" || doc.Version != 1 || doc.Name != "Pancakes" || len(doc.Tags) != 1 || doc.Tags[0] != "Family" ||
			len(doc.Ingredients) != 4 || doc.Ingredients[0].Unit.Abbreviation != "g" || doc.Ingredients[0].Food.Name != "flour" ||
			doc.Ingredients[3].Recipe == nil || doc.Ingredients[3].Recipe.Slug != "syrup" ||
			len(doc.Assets) != 1 || doc.Assets[0].File != "assets/01-card.pdf" || doc.Assets[0].Name != "Recipe card" {
			t.Fatalf("recipe.json: %s", files["recipe.json"])
		}
		// The file has names, not the ids of this server.
		for _, id := range []string{gram, flour, egg, family, pancakes.ID} {
			if bytes.Contains(files["recipe.json"], []byte(id)) {
				t.Fatalf("recipe.json has the id %s", id)
			}
		}

		res, data = admin.fetch(base+"/export/recipe.json", nil)
		if res.StatusCode != 200 || res.Header.Get("Content-Type") != "application/json" || res.Header.Get("Content-Disposition") != `attachment; filename=pancakes.json` {
			t.Fatalf("json export: %d %v", res.StatusCode, res.Header)
		}
		var plain struct {
			Format, Image string
			Assets        []any
		}
		if err := json.Unmarshal(data, &plain); err != nil || plain.Format != "mealie-recipe" || plain.Image != "" || len(plain.Assets) != 0 {
			t.Fatalf("json export: %v %s", err, data)
		}

		// A member of the household can export. Other groups and strangers cannot.
		if res, _ := ann.fetch(base+"/export/recipe.zip", nil); res.StatusCode != 200 {
			t.Fatalf("member: %d", res.StatusCode)
		}
		if res, _ := eve.fetch(base+"/export/recipe.zip", nil); res.StatusCode != 404 {
			t.Fatalf("other group: %d", res.StatusCode)
		}
		if res, _ := anon.fetch(base+"/export/recipe.zip", nil); res.StatusCode != 401 {
			t.Fatalf("anonymous: %d", res.StatusCode)
		}
		if res, _ := admin.fetch(base+"/export/recipe.pdf", nil); res.StatusCode != 422 {
			t.Fatalf("unknown file: %d", res.StatusCode)
		}
	})

	t.Run("import in another group", func(t *testing.T) {
		var got fileImport
		if status := eve.upload("POST", "/api/v1/recipes/import/file", nil, "pancakes.zip", archive, &got); status != 201 {
			t.Fatalf("import: %d", status)
		}
		r := got.Recipe
		if r.ID == pancakes.ID || r.Name != "Pancakes" || r.Slug != "pancakes" || r.Description != "Thin ones." || r.PrepTime != "15 minutes" ||
			r.PrepSeconds == nil || *r.PrepSeconds != 900 || r.TotalSeconds == nil || *r.TotalSeconds != 2100 || r.Servings != 4 ||
			r.YieldQuantity != 8 || r.YieldText != "pancakes" || r.SourceURL != "https://example.com/pancakes" ||
			r.Nutrition["calories"] != "210" || r.Extras["source"] != "grandma" || !r.Settings.Public || !r.Settings.ShowNutrition || !r.Settings.DisableComments {
			t.Fatalf("recipe: %+v", r)
		}
		if !eq(names(r.Tags), []string{"Family"}) || !eq(names(r.Categories), []string{"Breakfast"}) || !eq(names(r.Tools), []string{"Frying pan"}) ||
			r.Tags[0].ID == family {
			t.Fatalf("organizers: %v %v %v", r.Tags, r.Categories, r.Tools)
		}
		if len(r.Ingredients) != 4 {
			t.Fatalf("ingredients: %+v", r.Ingredients)
		}
		a, b, c, d := r.Ingredients[0], r.Ingredients[1], r.Ingredients[2], r.Ingredients[3]
		if a.Title != "Batter" || a.Quantity == nil || *a.Quantity != 250 || a.Unit == nil || a.Unit.ID == gram || a.Unit.Name != "gram" ||
			a.Unit.PluralName != "grams" || a.Unit.Abbreviation != "g" || a.Food == nil || a.Food.ID == flour || a.Food.Name != "flour" ||
			a.Note != "sifted" || a.OriginalText != "250 g flour, sifted" {
			t.Errorf("line 1: %+v", a)
		}
		if len(a.Substitutions) != 2 || a.Substitutions[0].Food == nil || a.Substitutions[0].Food.Name != "spelt flour" ||
			a.Substitutions[0].Food.ID == spelt || a.Substitutions[0].Note != "a little less" || a.Substitutions[1].Food != nil || a.Substitutions[1].Note != "or a gluten-free mix" {
			t.Errorf("substitutions: %+v", a.Substitutions)
		}
		if b.Quantity == nil || *b.Quantity != 3 || b.Food == nil || b.Food.Name != "egg" || b.Food.PluralName != "eggs" || b.Unit != nil {
			t.Errorf("line 2: %+v", b)
		}
		if c.Note != "a pinch of salt" || c.Food != nil || c.Quantity != nil {
			t.Errorf("line 3: %+v", c)
		}
		// Eve has no recipe with the name Syrup, so the line is text.
		if d.Recipe != nil || d.Quantity != nil || d.Note != "1 Syrup" || d.OriginalText != "1 Syrup" {
			t.Errorf("line 4: %+v", d)
		}
		if !eq(got.Warnings, []string{"ingredients_as_text"}) {
			t.Errorf("warnings: %v", got.Warnings)
		}
		if len(r.Instructions) != 2 || r.Instructions[0].Title != "Batter" || !eq(r.Instructions[0].IngredientIDs, []string{a.ID, b.ID}) ||
			r.Instructions[1].Summary != "Fry" || r.Instructions[1].DurationSeconds == nil || *r.Instructions[1].DurationSeconds != 120 ||
			len(r.Instructions[1].IngredientIDs) != 0 {
			t.Errorf("steps: %+v", r.Instructions)
		}
		if len(r.Notes) != 1 || r.Notes[0].Title != "Tip" || r.Notes[0].Text != "Rest the batter." {
			t.Errorf("notes: %+v", r.Notes)
		}
		if len(r.Assets) != 1 || r.Assets[0].Name != "Recipe card" || r.Assets[0].FileName != "card.pdf" {
			t.Fatalf("assets: %+v", r.Assets)
		}
		if res, data := eve.fetch(r.Assets[0].URL, nil); res.StatusCode != 200 || string(data) != string(card) {
			t.Errorf("asset file: %d %q", res.StatusCode, data)
		}
		if (r.Image != nil) != hasVips {
			t.Errorf("image: %v", r.Image)
		}
		if r.Image != nil {
			if res, data := eve.fetch(r.Image.Original, nil); res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/webp" || len(data) == 0 {
				t.Errorf("image file: %d", res.StatusCode)
			}
		}
		// Ben's group did not get anything.
		if n := count(admin, "/api/v1/recipes"); n != 2 {
			t.Errorf("Ben has %d recipes", n)
		}

		// A second import makes a second recipe and no second unit, food or tag.
		var again fileImport
		if status := eve.upload("POST", "/api/v1/recipes/import/file", nil, "pancakes.zip", archive, &again); status != 201 {
			t.Fatalf("second import: %d", status)
		}
		if again.Recipe.Slug != "pancakes-1" || again.Recipe.Ingredients[0].Unit.ID != a.Unit.ID || again.Recipe.Ingredients[0].Food.ID != a.Food.ID ||
			again.Recipe.Tags[0].ID != r.Tags[0].ID || again.Recipe.Ingredients[0].ID == a.ID {
			t.Errorf("second import: %+v", again.Recipe)
		}
		if u, f, tg := count(eve, "/api/v1/units"), count(eve, "/api/v1/foods"), count(eve, "/api/v1/tags"); u != 1 || f != 3 || tg != 1 {
			t.Errorf("Eve has %d units, %d foods, %d tags", u, f, tg)
		}
	})

	t.Run("import in the same group", func(t *testing.T) {
		// Ben has the recipe Syrup, so the line keeps its link.
		var got fileImport
		if status := admin.upload("POST", "/api/v1/recipes/import/file", nil, "pancakes.zip", archive, &got); status != 201 {
			t.Fatalf("import: %d", status)
		}
		d := got.Recipe.Ingredients[3]
		if got.Recipe.Slug != "pancakes-1" || d.Recipe == nil || d.Recipe.ID != syrup || d.Quantity == nil || *d.Quantity != 1 ||
			got.Recipe.Ingredients[0].Unit.ID != gram || got.Recipe.Ingredients[0].Food.ID != flour || len(got.Warnings) != 0 || got.Warnings == nil {
			t.Fatalf("import: %+v warnings %v", got.Recipe, got.Warnings)
		}
	})

	doc := func(o obj) []byte {
		o["format"], o["version"] = "mealie-recipe", 1
		data, _ := json.Marshal(o)
		return data
	}

	t.Run("a person who cannot edit reference data", func(t *testing.T) {
		data := doc(obj{
			"name": "Dressing", "tags": []string{"Family", "Sauces"},
			"ingredients": []obj{
				{"quantity": 3, "unit": obj{"name": "glug", "pluralName": "glugs"}, "food": obj{"name": "olive oil"}, "note": "good"},
				{"quantity": 20, "unit": obj{"name": "Grams"}, "food": obj{"name": "Eggs"}},
				{"quantity": 2, "food": obj{"name": "flour"}, "substitutions": []obj{{"food": obj{"name": "rice flour"}, "note": "finer"}}},
			},
		})
		var got fileImport
		if status := ann.upload("POST", "/api/v1/recipes/import/file", nil, "dressing.json", data, &got); status != 201 {
			t.Fatalf("import: %d", status)
		}
		r := got.Recipe
		a, b, c := r.Ingredients[0], r.Ingredients[1], r.Ingredients[2]
		if a.Unit != nil || a.Food != nil || a.Quantity != nil || a.Note != "3 glugs olive oil, good" || a.OriginalText != a.Note {
			t.Errorf("line 1: %+v", a)
		}
		// The names find the unit and the food also in another case and in the plural.
		if b.Unit == nil || b.Unit.ID != gram || b.Food == nil || b.Food.ID != egg {
			t.Errorf("line 2: %+v", b)
		}
		if c.Food == nil || c.Food.ID != flour || len(c.Substitutions) != 1 || c.Substitutions[0].Food != nil || c.Substitutions[0].Note != "rice flour, finer" {
			t.Errorf("line 3: %+v", c)
		}
		if !eq(names(r.Tags), []string{"Family"}) || !eq(got.Warnings, []string{"ingredients_as_text"}) {
			t.Errorf("tags %v, warnings %v", names(r.Tags), got.Warnings)
		}
		if u, tg := count(admin, "/api/v1/units"), count(admin, "/api/v1/tags"); u != 1 || tg != 1 {
			t.Errorf("the import made reference data: %d units, %d tags", u, tg)
		}
	})

	t.Run("pasted JSON", func(t *testing.T) {
		var got fileImport
		eve.want(201, "POST", "/api/v1/recipes/import/html", obj{"data": string(doc(obj{"name": "Tea", "ingredients": []obj{{"note": "1 tea bag"}}}))}, &got)
		if got.Recipe.Name != "Tea" || len(got.Recipe.Ingredients) != 1 || got.Recipe.Ingredients[0].Note != "1 tea bag" || len(got.Warnings) != 0 {
			t.Fatalf("pasted: %+v", got)
		}
		eve.want(422, "POST", "/api/v1/recipes/import/html", obj{"data": `{"format":"mealie-recipe","version":2,"name":"Tea"}`}, nil)
	})

	t.Run("a recipe zip file of Mealie 3", func(t *testing.T) {
		raw, err := os.ReadFile("../recipezip/testdata/mealie3_snake.json")
		if err != nil {
			t.Fatal(err)
		}
		files := map[string][]byte{"grandmas-pancakes.json": raw}
		if hasVips {
			files["original.webp"] = testJPEG(t, 120, 80)
		}
		var got fileImport
		if status := eve.upload("POST", "/api/v1/recipes/import/file", nil, "grandmas-pancakes.zip", zipFiles(t, files), &got); status != 201 {
			t.Fatalf("import: %d", status)
		}
		r := got.Recipe
		if r.Name != "Grandma's Pancakes" || r.Slug != "grandma-s-pancakes" || r.PrepSeconds == nil || *r.PrepSeconds != 900 ||
			r.Servings != 4 || r.YieldText != "pancakes" || r.SourceURL != "https://example.com/pancakes" || r.Nutrition["proteinContent"] != "7 g" ||
			!eq(names(r.Tags), []string{"Family", "Quick"}) || len(r.Ingredients) != 3 || len(r.Instructions) != 2 || len(r.Notes) != 1 ||
			(r.Image != nil) != hasVips || len(got.Warnings) != 0 {
			t.Fatalf("recipe: %+v warnings %v", r, got.Warnings)
		}
		a := r.Ingredients[0]
		if a.Unit == nil || a.Unit.Name != "gram" || a.Food == nil || a.Food.Name != "flour" || a.Quantity == nil || *a.Quantity != 250 ||
			r.Ingredients[2].Note != "a pinch of salt" || r.Ingredients[2].Quantity != nil ||
			!eq(r.Instructions[0].IngredientIDs, []string{a.ID, r.Ingredients[1].ID}) {
			t.Fatalf("content: %+v %+v", r.Ingredients, r.Instructions)
		}
	})

	t.Run("a picture that is not a picture", func(t *testing.T) {
		data := zipFiles(t, map[string][]byte{
			"recipe.json": doc(obj{"name": "Toast", "image": "image.webp", "assets": []obj{{"name": "Lost", "fileName": "lost.txt", "file": "assets/01-lost.txt"}}}),
			"image.webp":  []byte("this is text"),
		})
		var got fileImport
		if status := eve.upload("POST", "/api/v1/recipes/import/file", nil, "toast.zip", data, &got); status != 201 {
			t.Fatalf("import: %d", status)
		}
		if got.Recipe.Name != "Toast" || got.Recipe.Image != nil || len(got.Recipe.Assets) != 0 || !eq(got.Warnings, []string{"image_failed", "asset_failed"}) {
			t.Fatalf("import: %+v", got)
		}
	})

	t.Run("refuses", func(t *testing.T) {
		before := count(eve, "/api/v1/recipes")
		for name, tc := range map[string]struct {
			data []byte
			want int
		}{
			"text":              {[]byte("Pancakes: mix and fry."), 422},
			"schema.org":        {[]byte(`{"@context":"https://schema.org","@type":"Recipe","name":"Tea"}`), 422},
			"a newer version":   {[]byte(`{"format":"mealie-recipe","version":2,"name":"Tea"}`), 422},
			"no name":           {doc(obj{"name": " "}), 422},
			"zip, no recipe":    {zipFiles(t, map[string][]byte{"readme.txt": []byte("hello")}), 422},
			"zip, newer":        {zipFiles(t, map[string][]byte{"recipe.json": []byte(`{"format":"mealie-recipe","version":9,"name":"Tea"}`)}), 422},
			"zip, cut off":      {archive[:len(archive)/2], 422},
			"large JSON":        {[]byte(`{"format":"mealie-recipe","version":1,"name":"Tea","description":"` + strings.Repeat("a", 4<<20) + `"}`), 413},
			"an unknown recipe": {doc(obj{"name": "Stew", "ingredients": []obj{{"quantity": -4, "note": "x"}}}), 201},
		} {
			if got := eve.upload("POST", "/api/v1/recipes/import/file", nil, "file", tc.data, nil); got != tc.want {
				t.Errorf("%s: status %d, want %d", name, got, tc.want)
			}
		}
		if got := count(eve, "/api/v1/recipes"); got != before+1 {
			t.Errorf("the refused files made %d recipes", got-before-1)
		}
		if got := eve.upload("POST", "/api/v1/recipes/import/file", nil, "", nil, nil); got != 422 {
			t.Errorf("no file: %d", got)
		}
		if got := anon.upload("POST", "/api/v1/recipes/import/file", nil, "pancakes.zip", archive, nil); got != 401 {
			t.Errorf("anonymous: %d", got)
		}
	})
}
