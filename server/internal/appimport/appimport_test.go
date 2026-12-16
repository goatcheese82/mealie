package appimport

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/scrape"
)

// The files in testdata are the exports that Mealie tests its importers with.

func readFile(t *testing.T, app, name string) []Recipe {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return readBytes(t, app, data)
}

func readBytes(t *testing.T, app string, data []byte) []Recipe {
	t.Helper()
	var out []Recipe
	err := Read(app, bytes.NewReader(data), int64(len(data)), func(r Recipe) error {
		out = append(out, r)
		return nil
	})
	if err != nil {
		t.Fatalf("Read(%s): %v", app, err)
	}
	return out
}

func names(list []Recipe) []string {
	out := make([]string, len(list))
	for i, r := range list {
		out[i] = r.Name
		if r.Problem != nil {
			out[i] += " (" + r.Problem.Error() + ")"
		}
	}
	return out
}

func find(t *testing.T, list []Recipe, name string) Recipe {
	t.Helper()
	for _, r := range list {
		if r.Name == name {
			return r
		}
	}
	t.Fatalf("no recipe %q in %q", name, names(list))
	return Recipe{}
}

func texts(lines []scrape.TextLine) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = l.Text
	}
	return out
}

func notes(list []recipes.IngredientInput) []string {
	out := make([]string, len(list))
	for i, l := range list {
		out[i] = l.Note
	}
	return out
}

func equal(t *testing.T, what string, got, want any) {
	t.Helper()
	if g, w := strings.TrimSpace(toString(got)), strings.TrimSpace(toString(want)); g != w {
		t.Errorf("%s = %s, want %s", what, g, w)
	}
}

func toString(v any) string {
	switch x := v.(type) {
	case []string:
		return "[" + strings.Join(x, " | ") + "]"
	case *int32:
		if x == nil {
			return "nil"
		}
		return fmt.Sprint(*x)
	}
	return fmt.Sprint(v)
}

func TestPaprika(t *testing.T) {
	list := readFile(t, Paprika, "paprika.zip")
	equal(t, "names", names(list), []string{
		"Zucchini Rolls with Goat Cheese and Mint", "Zucchini-Kartoffel-Frittata", "Zucchinipuffer",
		"Zweimal gebratenes Hähnchen mit Gemüse und Nudeln", "Zwiebelrostbraten mit selbstgemachten Spätzle",
	})
	r := find(t, list, "Zucchini Rolls with Goat Cheese and Mint")
	in := r.Draft.Recipe
	equal(t, "yield", in.YieldText, "about 20 rolls")
	equal(t, "prep", in.PrepSeconds, 1800)
	equal(t, "source", in.SourceURL, "http://www.seriouseats.com/recipes/2012/03/zucchini-rolls-with-goat-cheese-and-mint.html")
	equal(t, "categories", r.Draft.Categories, []string{"Grill", "Käse", "Vegetarisch", "Vorspeißen"})
	equal(t, "tags", r.Draft.Tags, r.Draft.Categories)
	equal(t, "ingredients", len(in.Ingredients), 12)
	equal(t, "steps", len(in.Instructions), 4)
	if strings.HasPrefix(in.Instructions[0].Text, "1.") {
		t.Errorf("the number of the step stayed: %q", in.Instructions[0].Text)
	}
	if !isImage(r.Image) || r.Draft.ImageURL != "" {
		t.Errorf("image = %d bytes, url %q; want the photo of the file", len(r.Image), r.Draft.ImageURL)
	}
}

func TestNextcloud(t *testing.T) {
	list := readFile(t, Nextcloud, "nextcloud.zip")
	equal(t, "names", names(list), []string{"Air Fryer Shrimp", "Chicken Parmigiana", "Skillet Shepherd's Pie"})
	r := find(t, list, "Air Fryer Shrimp")
	in := r.Draft.Recipe
	equal(t, "ingredients", len(in.Ingredients), 7)
	equal(t, "steps", len(in.Instructions), 6)
	equal(t, "total", in.TotalSeconds, 23*60)
	equal(t, "source", in.SourceURL, "https://www.crunchycreamysweet.com/air-fryer-shrimp/")
	equal(t, "calories", in.Nutrition["calories"], "134 kcal")
	if !isImage(r.Image) || r.Draft.ImageURL != "" {
		t.Errorf("image = %d bytes, url %q; want full.jpg", len(r.Image), r.Draft.ImageURL)
	}
	// This recipe has no full.jpg: the picture is the one of its page.
	pie := find(t, list, "Skillet Shepherd's Pie")
	if pie.Image != nil || !strings.HasPrefix(pie.Draft.ImageURL, "https://") {
		t.Errorf("pie image = %d bytes, url %q; want the address", len(pie.Image), pie.Draft.ImageURL)
	}
}

func TestTandoor(t *testing.T) {
	list := readFile(t, Tandoor, "tandoor.zip")
	equal(t, "names", names(list), []string{"“Texas Red” Chili"})
	r := list[0]
	in := r.Draft.Recipe
	equal(t, "tags", r.Draft.Tags, []string{"American", "Course: Main", "Southwest", "Technique: cocotte"})
	equal(t, "first ingredient", in.Ingredients[0].Note, "2 oz New Mexico chile, dry (57 g)")
	equal(t, "ingredients", len(in.Ingredients), 12)
	equal(t, "total", in.TotalSeconds, 120)
	equal(t, "servings", in.Servings, 1)
	if !isImage(r.Image) {
		t.Error("the recipe has no image")
	}
}

func TestChowdown(t *testing.T) {
	list := readFile(t, Chowdown, "chowdown.zip")
	equal(t, "names", names(list), []string{"Roasted Brussels Sprouts", "Roasted Okra"})
	r := find(t, list, "Roasted Okra")
	in := r.Draft.Recipe
	equal(t, "tags", r.Draft.Tags, []string{"sides", "vegetables"})
	equal(t, "ingredients", notes(in.Ingredients), []string{"1 bunch of okra", "salt, pepper, etc to taste"})
	equal(t, "steps", len(in.Instructions), 4)
	if !strings.HasPrefix(in.Description, "I love me some okra") {
		t.Errorf("description = %q", in.Description)
	}
	if !isImage(r.Image) {
		t.Error("the recipe has no image")
	}
}

func TestCopyMeThat(t *testing.T) {
	list := readFile(t, CopyMeThat, "copymethat.zip")
	equal(t, "names", names(list), []string{"Classic Stuffed Shells", "Crockpot Cilantro Lime Chicken", "Spam Zoodles"})
	r := find(t, list, "Crockpot Cilantro Lime Chicken")
	equal(t, "tags", r.Draft.Tags, []string{"chicken", "dinner", "instantpot", "slowcooker", "texmex"})
	equal(t, "rating", r.Rating, 4)
	equal(t, "servings", r.Draft.Recipe.Servings, 4)
	equal(t, "notes", len(r.Draft.Recipe.Notes), 3)
	if !isImage(r.Image) {
		t.Error("the recipe has no image")
	}
}

func TestRecipeKeeper(t *testing.T) {
	list := readFile(t, RecipeKeeper, "recipekeeper.zip")
	equal(t, "count", len(list), 8)
	r := find(t, list, "Baked Salmon Fillets Dijon")
	in := r.Draft.Recipe
	equal(t, "tags", r.Draft.Tags, []string{"Main Dish"})
	equal(t, "categories", r.Draft.Categories, []string{"Fish"})
	equal(t, "rating", r.Rating, 5)
	equal(t, "prep", in.PrepSeconds, 600)
	equal(t, "cook", in.PerformSeconds, 900)
	equal(t, "fat", in.Nutrition["fatContent"], "21.5")
	equal(t, "ingredients", len(in.Ingredients), 5)
	equal(t, "first step", in.Instructions[0].Text, "Preheat oven to 400 degrees F (200 degrees C). Line a shallow baking pan with aluminum foil.")
	if !isImage(r.Image) {
		t.Error("the recipe has no image")
	}
	// A time of zero is no time.
	pie := find(t, list, "Baker's Corner 100% Pure Pumpkin + Pumpkin Pie Recipe | ALDI REVIEWER")
	equal(t, "zero prep", pie.Draft.Recipe.PrepTime+toString(pie.Draft.Recipe.PrepSeconds), "nil")
}

func TestCookn(t *testing.T) {
	list := readFile(t, Cookn, "cookn.zip")
	equal(t, "names", names(list), []string{"Raspberry Bread Pudding", "Macadamia Chicken", "Fresh Fruit Pizza"})
	r := list[0]
	in := r.Draft.Recipe
	equal(t, "categories", r.Draft.Categories, []string{"Pencourt Recipes - Mains"})
	equal(t, "first ingredient", in.Ingredients[0].Note, "1 1/2 loaves aged white bread")
	equal(t, "servings", in.Servings, 12)
	equal(t, "first step", in.Instructions[0].Text, "In a large bowl, combine 1 qt cream, 3 c sugar, egg and 1 tsp vanilla and beat until well combined.")
	// The file is in Windows-1252: "1½ inch".
	if !strings.Contains(in.Instructions[1].Text, "1½ inch") {
		t.Errorf("second step = %q, want 1½", in.Instructions[1].Text)
	}
	equal(t, "one quarter cup", list[1].Draft.Recipe.Ingredients[0].Note, "1/4 cup soy sauce")
	for _, rec := range list {
		if !isImage(rec.Image) {
			t.Errorf("%s has no image", rec.Name)
		}
	}
}

func TestMyRecipeBox(t *testing.T) {
	list := readFile(t, MyRecipeBox, "myrecipebox.csv")
	r := find(t, list, "Air fryer Sliced potatoes")
	in := r.Draft.Recipe
	equal(t, "prep", in.PrepSeconds, 600)
	equal(t, "total", in.TotalSeconds, 1500)
	equal(t, "steps", len(in.Instructions), 6)
	equal(t, "protein", in.Nutrition["proteinContent"], "3 g")
	equal(t, "categories", r.Draft.Categories, []string{"Sides"})
	if !strings.HasPrefix(r.Draft.ImageURL, "https://www.airfryeryum.com/") {
		t.Errorf("image url = %q", r.Draft.ImageURL)
	}
}

func TestPlanToEat(t *testing.T) {
	for _, file := range []string{"plantoeat.csv", "plantoeat.zip"} {
		list := readFile(t, PlanToEat, file)
		equal(t, file+" names", names(list), []string{"Test Recipe", "Test Recipe2"})
		r := list[0]
		in := r.Draft.Recipe
		equal(t, "categories", r.Draft.Categories, []string{"Main Course", "American"})
		equal(t, "tags", r.Draft.Tags, []string{"Allergen-Friendly", "Cheap", "Test", "Beans"})
		equal(t, "headings", []string{in.Ingredients[0].Title, in.Ingredients[1].Title}, []string{"Heading", "Heading2"})
		equal(t, "ingredients", len(in.Ingredients), 2)
		equal(t, "prep", in.PrepSeconds, 75*60)
		equal(t, "rating", r.Rating, 3)
		equal(t, "calories", in.Nutrition["calories"], "13")
	}
}

func TestReadErrors(t *testing.T) {
	if err := Read("nope", bytes.NewReader(nil), 0, nil); !errors.Is(err, ErrUnknownApp) {
		t.Errorf("unknown app: %v", err)
	}
	text := []byte("not a zip file")
	for _, app := range []string{Paprika, Nextcloud, Tandoor, Chowdown, CopyMeThat, Cookn, RecipeKeeper} {
		err := Read(app, bytes.NewReader(text), int64(len(text)), func(Recipe) error { return nil })
		if !errors.Is(err, ErrNotExport) {
			t.Errorf("%s with text: %v, want ErrNotExport", app, err)
		}
	}
	// An export of another app has no recipe of this one.
	data, _ := os.ReadFile("testdata/nextcloud.zip")
	err := Read(Paprika, bytes.NewReader(data), int64(len(data)), func(Recipe) error { return nil })
	if !errors.Is(err, ErrNotExport) {
		t.Errorf("Nextcloud as Paprika: %v", err)
	}
	csv, _ := os.ReadFile("testdata/plantoeat.csv")
	err = Read(MyRecipeBox, bytes.NewReader(csv), int64(len(csv)), func(Recipe) error { return nil })
	if !errors.Is(err, ErrNotExport) {
		t.Errorf("Plan to Eat as My Recipe Box: %v", err)
	}
	stop := errors.New("stop")
	err = Read(PlanToEat, bytes.NewReader(csv), int64(len(csv)), func(Recipe) error { return stop })
	if !errors.Is(err, stop) {
		t.Errorf("an error of fn: %v", err)
	}
}

// zipOf makes a zip file of the named files.
func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, body := range files {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		f.Write([]byte(body))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestLinksStayInTheArchive(t *testing.T) {
	jpeg := "\xff\xd8\xff\xe0fake"
	data := zipOf(t, map[string]string{
		"site/_recipes/a.md":            "---\ntitle: A\nimage: ../../../secret.jpg\ningredients:\n- salt\n---\n",
		"site/_recipes/b.md":            "---\ntitle: B\nimage: /etc/passwd\n---\n",
		"site/_recipes/c.md":            "---\ntitle: C\nimage: c.jpg\n---\n",
		"secret.jpg":                    jpeg,
		"site/images/c.jpg":             jpeg,
		"__MACOSX/site/_recipes/._a.md": "junk",
	})
	list := readBytes(t, Chowdown, data)
	equal(t, "names", names(list), []string{"A", "B", "C"})
	if list[0].Image != nil || list[1].Image != nil {
		t.Error("a link out of the archive gave a picture")
	}
	if list[2].Image == nil {
		t.Error("the picture in the folder of images is missing")
	}
}

func TestProblemRecipe(t *testing.T) {
	data := zipOf(t, map[string]string{
		"a.paprikarecipe": "not gzip",
	})
	list := readBytes(t, Paprika, data)
	if len(list) != 1 || list[0].Problem == nil || list[0].Name != "a" {
		t.Fatalf("got %q", names(list))
	}
}

func TestSteps(t *testing.T) {
	cases := []struct{ in, want []string }{
		{[]string{"1. Mix\n2. Bake\nuntil done"}, []string{"Mix", "Bake\nuntil done"}},
		{[]string{"Instructions\nMix it\n\nBake it"}, []string{"Mix it", "Bake it"}},
		{[]string{"Mix it\nBake it"}, []string{"Mix it", "Bake it"}},
		{[]string{"- Mix\n- Bake"}, []string{"Mix", "Bake"}},
		{[]string{"350 degrees for 1.5 hours"}, []string{"350 degrees for 1.5 hours"}},
	}
	for _, c := range cases {
		equal(t, c.in[0], texts(steps(c.in[0])), c.want)
	}
}

func TestHelpers(t *testing.T) {
	equal(t, "minutes 75", minutes("75"), "PT75M")
	equal(t, "minutes text", minutes("1 hour"), "1 hour")
	equal(t, "minutes 0", minutes("0"), "")
	equal(t, "duration PT0S", duration("PT0S"), "")
	equal(t, "duration PT0H0M", duration("PT0H0M"), "")
	equal(t, "duration PT10M", duration("PT10M"), "PT10M")
	equal(t, "amount 1 1/2", amountOf("1 1/2"), 1.5)
	equal(t, "amount 1/4", amountOf("1/4"), 0.25)
	equal(t, "amount a few", amountOf("a few"), 0)
	equal(t, "decode cp1252", decode([]byte{'1', 0xbd}), "1½")
	equal(t, "nutrient", nutrient("Saturated Fat"), "saturatedFatContent")
	equal(t, "organizers", organizers([]string{" a ", "A", "", "b"}), []string{"a", "b"})
	for name, ok := range map[string]bool{
		"a/b.json": true, "../a.json": false, "/a.json": false, "__MACOSX/a": false, "a/.DS_Store": false, `a\b.json`: true, "a/": false,
	} {
		if _, got := cleanName(name); got != ok {
			t.Errorf("cleanName(%q) = %v", name, got)
		}
	}
	equal(t, "inside", inside("site/images", "a.jpg"), "site/images/a.jpg")
	equal(t, "inside up", inside("site/images", "../../../x"), "")
	equal(t, "inside web", inside("site/images", "https://x/y.jpg"), "")
}
