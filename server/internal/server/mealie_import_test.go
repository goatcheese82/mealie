package server

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/goatcheese82/mealie/server/internal/mealieimport"
	"github.com/goatcheese82/mealie/server/internal/media"
)

// TestMealieImport imports a backup that Mealie 3.33 made, and then uses
// the API as the people of that backup: they sign in with their Mealie
// passwords and every recipe is there.
func TestMealieImport(t *testing.T) {
	e := newEnv(t, false)
	backup, err := mealieimport.Open("../mealieimport/testdata/mealie-3.33-backup.zip")
	if err != nil {
		t.Fatal(err)
	}
	defer backup.Close()
	files := media.New(e.dataDir)
	images := files.CanConvertImages()
	if !images && os.Getenv("MEALIE_REQUIRE_VIPS") != "" {
		t.Fatal("vipsthumbnail is not installed")
	}
	report, err := mealieimport.Run(context.Background(), e.pool, files, backup, mealieimport.Options{NoImages: !images})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("warnings: %q", report.Warnings)

	// The passwords are the ones testdata/make-backup.py gave to Mealie.
	admin := newClient(t, e.url)
	var who me
	admin.want(200, "POST", "/api/v1/auth/login", map[string]string{"login": "changeme@example.com", "password": "MyPassword"}, &who)
	if !who.Permissions.Admin {
		t.Errorf("the admin of Mealie is not an admin here: %+v", who)
	}
	anna := newClient(t, e.url)
	// Mealie had "Anna Maria". A username here has no space.
	anna.want(200, "POST", "/api/v1/auth/login", map[string]string{"login": "Anna-Maria", "password": "fixture-password-2"}, nil)
	admin.want(401, "POST", "/api/v1/auth/login", map[string]string{"login": "changeme@example.com", "password": "not-the-password"}, nil)

	type ref struct{ ID, Name, Slug string }
	type recipe struct {
		ID, Name, Slug, Description, HouseholdID, OwnerID, TotalTime string
		TotalSeconds                                                 *int
		Servings, YieldQuantity                                      float64
		Tags, Categories, Tools                                      []ref
		Image                                                        *struct{ Original, Small string }
		Nutrition                                                    map[string]string
		Extras                                                       map[string]any
		Settings                                                     struct{ Public, ShowNutrition, ShowAssets, Locked bool }
		Ingredients                                                  []struct {
			ID, Title, Note, OriginalText string
			Quantity                      *float64
			Unit, Food                    *struct{ ID, Name string }
			Recipe                        *ref
			Substitutions                 []struct {
				Food *struct{ Name string }
				Note string
			}
		}
		Instructions []struct {
			ID, Title, Summary, Text string
			IngredientIDs            []string `json:"ingredientIds"`
		}
		Notes  []struct{ Title, Text string }
		Assets []struct{ ID, Name, FileName, ContentType, URL string }
	}
	var list struct{ Items []recipe }
	admin.want(200, "GET", "/api/v1/recipes?sort=name", nil, &list)
	if len(list.Items) != 4 {
		t.Fatalf("recipes: %+v", list.Items)
	}
	// Every recipe opens, by id and by slug, for both people.
	recipes := map[string]recipe{}
	for _, item := range list.Items {
		var full, bySlug recipe
		admin.want(200, "GET", "/api/v1/recipes/"+item.ID, nil, &full)
		anna.want(200, "GET", "/api/v1/recipes/slug/"+item.Slug, nil, &bySlug)
		if full.ID != bySlug.ID || full.Name != item.Name {
			t.Errorf("recipe %s: %+v %+v", item.Slug, full, bySlug)
		}
		recipes[item.Slug] = full
	}

	soup := recipes["tomato-soup"]
	if soup.Description != "A **warm** bowl for cold days." || soup.TotalTime != "1 hour" || soup.TotalSeconds == nil || *soup.TotalSeconds != 3600 ||
		soup.Servings != 4 || soup.YieldQuantity != 1.5 || soup.OwnerID != who.ID {
		t.Errorf("soup: %+v", soup)
	}
	if len(soup.Tags) != 3 || len(soup.Categories) != 1 || len(soup.Tools) != 1 || soup.Tools[0].Name != "Dutch oven" {
		t.Errorf("organizers of the soup: %+v %+v %+v", soup.Tags, soup.Categories, soup.Tools)
	}
	if soup.Nutrition["calories"] != "250" || soup.Nutrition["proteinContent"] != "4.5" || soup.Extras["source"] != "grandma" ||
		!soup.Settings.Public || !soup.Settings.ShowNutrition || !soup.Settings.ShowAssets || !soup.Settings.Locked {
		t.Errorf("documents and settings of the soup: %+v %+v %+v", soup.Nutrition, soup.Extras, soup.Settings)
	}
	if len(soup.Ingredients) != 5 {
		t.Fatalf("ingredients of the soup: %+v", soup.Ingredients)
	}
	tomato, butter, salt, bread, stock := soup.Ingredients[0], soup.Ingredients[1], soup.Ingredients[2], soup.Ingredients[3], soup.Ingredients[4]
	if tomato.Title != "Soup" || *tomato.Quantity != 1.5 || tomato.Unit.Name != "cup" || tomato.Food.Name != "tomato" ||
		tomato.Note != "chopped" || tomato.OriginalText != "1 1/2 cups chopped tomatoes" {
		t.Errorf("tomato: %+v", tomato)
	}
	if len(butter.Substitutions) != 2 || butter.Substitutions[0].Food.Name != "margarine" || butter.Substitutions[0].Note != "vegan" ||
		butter.Substitutions[1].Food != nil || butter.Substitutions[1].Note != "olive oil" {
		t.Errorf("substitutions of the butter: %+v", butter.Substitutions)
	}
	if salt.Quantity != nil || salt.Note != "to taste" || bread.Title != "To serve" || bread.Food != nil {
		t.Errorf("salt %+v, bread %+v", salt, bread)
	}
	if stock.Recipe == nil || stock.Recipe.Slug != "vegetable-stock" || *stock.Quantity != 0.5 {
		t.Errorf("a recipe as an ingredient: %+v", stock)
	}
	if len(soup.Instructions) != 2 || soup.Instructions[0].Title != "Cook" || soup.Instructions[0].Summary != "Soften" ||
		strings.Join(soup.Instructions[0].IngredientIDs, ",") != tomato.ID+","+butter.ID ||
		strings.Join(soup.Instructions[1].IngredientIDs, ",") != salt.ID+","+stock.ID {
		t.Errorf("steps of the soup: %+v", soup.Instructions)
	}
	if len(soup.Notes) != 2 || soup.Notes[0].Title != "Storage" || soup.Notes[1].Text != "Freezes well." {
		t.Errorf("notes of the soup: %+v", soup.Notes)
	}

	// The attached files download, and the image of the second step is one of them.
	if len(soup.Assets) != 2 {
		t.Fatalf("assets of the soup: %+v", soup.Assets)
	}
	for _, a := range soup.Assets {
		res, data := anna.fetch(a.URL, nil)
		if res.StatusCode != 200 || len(data) == 0 || res.Header.Get("Content-Type") != a.ContentType {
			t.Errorf("asset %s: %d, %d bytes, %s", a.FileName, res.StatusCode, len(data), res.Header.Get("Content-Type"))
		}
		switch a.FileName {
		case "recipe-card.pdf":
			if a.Name != "Recipe card" || !strings.HasPrefix(string(data), "%PDF") {
				t.Errorf("the card: %+v", a)
			}
		case "step-photo.png":
			if want := "Add the stock. Season.\n\n![](" + a.URL + ")"; soup.Instructions[1].Text != want {
				t.Errorf("text of the second step:\n got %q\nwant %q", soup.Instructions[1].Text, want)
			}
		default:
			t.Errorf("asset: %+v", a)
		}
	}
	if images {
		if soup.Image == nil {
			t.Fatal("the soup has no image")
		}
		res, data := admin.fetch(soup.Image.Small, nil)
		if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/webp" || len(data) == 0 {
			t.Errorf("image of the soup: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
		}
	}
	if recipes["soda-bread"].Image != nil || len(recipes["soda-bread"].Ingredients) != 2 {
		t.Errorf("bread: %+v", recipes["soda-bread"])
	}

	// In Mealie a recipe is in the household of its owner.
	pie := recipes["apple-pie"]
	if pie.Name != "Äpple Pie" || pie.HouseholdID == soup.HouseholdID || pie.OwnerID == who.ID {
		t.Errorf("pie: %+v", pie)
	}
	// The soup is locked, and Anna is not its owner or an admin.
	if got := anna.call("DELETE", "/api/v1/recipes/"+soup.ID, nil, nil); got != 403 {
		t.Errorf("Anna deletes the soup: %d", got)
	}

	// Foods come with their label, aliases, on-hand mark and substitutions.
	var foods struct {
		Items []struct {
			ID, Name, PluralName string
			LabelID              *string
			Aliases              []string
			OnHand               bool
			Extras               map[string]any
			Substitutions        []struct {
				Food *struct{ Name string }
				Note string
			}
		}
	}
	admin.want(200, "GET", "/api/v1/foods?q=butter", nil, &foods)
	if len(foods.Items) == 0 || foods.Items[0].Name != "butter" || foods.Items[0].LabelID == nil || !foods.Items[0].OnHand ||
		len(foods.Items[0].Substitutions) != 2 || foods.Items[0].Substitutions[0].Food.Name != "margarine" {
		t.Errorf("butter: %+v", foods.Items)
	}
	admin.want(200, "GET", "/api/v1/foods?q=margarine", nil, &foods)
	if len(foods.Items) != 1 || foods.Items[0].PluralName != "margarines" || strings.Join(foods.Items[0].Aliases, ",") != "oleo" ||
		foods.Items[0].Extras["aisle"] != "7" {
		t.Errorf("margarine: %+v", foods.Items)
	}
	var units struct {
		Items []struct {
			Name, Abbreviation string
			UseAbbreviation    bool
			Aliases            []string
		}
	}
	admin.want(200, "GET", "/api/v1/units?q=smidgen", nil, &units)
	if len(units.Items) != 1 || units.Items[0].Abbreviation != "smg" || !units.Items[0].UseAbbreviation || strings.Join(units.Items[0].Aliases, ",") != "smidge" {
		t.Errorf("smidgen: %+v", units.Items)
	}

	// An imported recipe can be changed and saved.
	admin.want(200, "PUT", "/api/v1/recipes/"+recipes["soda-bread"].ID, map[string]any{
		"name": "Soda Bread", "description": "Changed.",
		"settings": map[string]bool{"public": false, "showNutrition": false, "showAssets": false, "landscapeView": false, "disableComments": false, "locked": false},
	}, nil)
}
