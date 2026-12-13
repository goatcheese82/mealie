package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
)

const importPage = `<!DOCTYPE html><html lang="en"><head><title>Soup page</title>
<script type="application/ld+json">{"@context":"https://schema.org","@type":"Recipe",
"name":"Tomato Soup","description":"A warm soup.","image":"%s","recipeYield":"4 servings",
"prepTime":"PT15M","cookTime":"PT1H","totalTime":"PT1H15M",
"recipeIngredient":["2 cups tomatoes","1 tbsp olive oil","salt"],
"recipeInstructions":[
 {"@type":"HowToSection","name":"Soup","itemListElement":[
   {"@type":"HowToStep","text":"Chop the tomatoes."},{"@type":"HowToStep","text":"Cook 20 minutes."}]},
 {"@type":"HowToSection","name":"Serve","itemListElement":[
   {"@type":"HowToStep","text":"Serve with bread."},{"@type":"HowToTip","text":"Use ripe tomatoes."}]}],
"nutrition":{"@type":"NutritionInformation","calories":"250 kcal"},
"keywords":"soup, quick","recipeCategory":["Dinner"]}</script></head><body></body></html>`

type imported struct {
	Recipe   recipe
	Warnings []string
}

// site is a recipe site on this machine.
func site(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	mux := http.NewServeMux()
	page := func(image string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			hits.Add(1)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprintf(w, importPage, image)
		}
	}
	mux.HandleFunc("/soup", page("/img/soup.jpg"))
	mux.HandleFunc("/no-image", page(""))
	mux.HandleFunc("/broken-image", page("/img/missing.jpg"))
	mux.HandleFunc("/text-image", page("/img/text.jpg"))
	// The picture is on an address that the server may not open.
	mux.HandleFunc("/private-image", page("http://169.254.169.254/soup.jpg"))
	mux.HandleFunc("/moved", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/soup", http.StatusMovedPermanently)
	})
	mux.HandleFunc("/to-private", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
	})
	mux.HandleFunc("/img/soup.jpg", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(testJPEG(t, 800, 600))
	})
	mux.HandleFunc("/img/text.jpg", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("this is not a picture")) })
	mux.HandleFunc("/title-only", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<html><head><meta property="og:title" content="A nice page"><meta property="og:description" content="About things"></head><body>hello</body></html>`))
	})
	mux.HandleFunc("/empty", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html><body>nothing</body></html>"))
	})
	mux.HandleFunc("/latin1", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=iso-8859-1")
		_, _ = w.Write([]byte(`<script type="application/ld+json">{"@type":"Recipe","name":"Cr` + "\xe8" + `me","recipeIngredient":["sucre"],"recipeInstructions":"M` + "\xe9" + `langer."}</script>`))
	})
	mux.HandleFunc("/forbidden", func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "no", http.StatusForbidden) })
	mux.HandleFunc("/huge", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "20000000")
		w.WriteHeader(http.StatusOK)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &hits
}

func TestRecipeImports(t *testing.T) {
	e := newEnv(t, true)
	admin, _ := e.setup(t, "ben")
	ann, _ := e.join(t, admin, "ann") // cannot edit reference data
	eve := newClient(t, e.url)        // another group
	eve.want(201, "POST", "/api/v1/auth/register", account("eve"), nil)
	web, hits := site(t)
	_, noVips := exec.LookPath("vipsthumbnail")

	const byURL, byHTML = "/api/v1/recipes/import/url", "/api/v1/recipes/import/html"
	lines := func(r recipe) []string {
		out := []string{}
		for _, i := range r.Ingredients {
			out = append(out, i.Title+"|"+i.Note+"|"+i.OriginalText)
		}
		return out
	}
	steps := func(r recipe) []string {
		out := []string{}
		for _, s := range r.Instructions {
			out = append(out, s.Title+"|"+s.Text)
		}
		return out
	}

	t.Run("from an address", func(t *testing.T) {
		var out imported
		admin.want(201, "POST", byURL, obj{"url": "Tomato soup - " + web.URL + "/soup", "importTags": true, "importCategories": true}, &out)
		r := out.Recipe
		if r.Name != "Tomato Soup" || r.Slug != "tomato-soup" || r.Description != "A warm soup." || r.SourceURL != web.URL+"/soup" {
			t.Fatalf("recipe: %+v", r)
		}
		if r.Servings != 4 || r.PrepSeconds == nil || *r.PrepSeconds != 900 || *r.PerformSeconds != 3600 || *r.TotalSeconds != 4500 || r.TotalTime != "" {
			t.Fatalf("numbers: %+v", r)
		}
		if !eq(lines(r), []string{"|2 cups tomatoes|2 cups tomatoes", "|1 tbsp olive oil|1 tbsp olive oil", "|salt|salt"}) {
			t.Fatalf("ingredients: %q", lines(r))
		}
		if !eq(steps(r), []string{"Soup|Chop the tomatoes.", "|Cook 20 minutes.", "Serve|Serve with bread."}) {
			t.Fatalf("steps: %q", steps(r))
		}
		if len(r.Notes) != 1 || r.Notes[0].Text != "Use ripe tomatoes." || r.Nutrition["calories"] != "250 kcal" {
			t.Fatalf("notes %+v nutrition %+v", r.Notes, r.Nutrition)
		}
		if !eq(names(r.Tags), []string{"Quick", "Soup"}) || !eq(names(r.Categories), []string{"Dinner"}) || !r.CanEdit {
			t.Fatalf("tags %v categories %v", names(r.Tags), names(r.Categories))
		}
		if noVips != nil {
			if !eq(out.Warnings, []string{"image_failed"}) || r.Image != nil {
				t.Fatalf("without the libvips tools: %v %+v", out.Warnings, r.Image)
			}
		} else {
			if len(out.Warnings) != 0 || r.Image == nil {
				t.Fatalf("warnings %v image %+v", out.Warnings, r.Image)
			}
			res, data := admin.fetch(r.Image.Small, nil)
			if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/webp" || len(data) == 0 {
				t.Fatalf("image: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
			}
		}
		// The saved recipe is the same as the answer.
		var again recipe
		admin.want(200, "GET", "/api/v1/recipes/"+r.ID, nil, &again)
		if again.Name != r.Name || !eq(lines(again), lines(r)) || (again.Image == nil) != (r.Image == nil) {
			t.Fatalf("saved: %+v", again)
		}
		// A second import of the same page makes a second recipe.
		admin.want(201, "POST", byURL, obj{"url": web.URL + "/moved"}, &out)
		if out.Recipe.Slug != "tomato-soup-1" || out.Recipe.SourceURL != web.URL+"/moved" || len(out.Recipe.Tags)+len(out.Recipe.Categories) != 0 {
			t.Fatalf("second: %+v", out.Recipe)
		}
		// The page can be saved again as it is, so every text fits the limits.
		admin.want(200, "PUT", "/api/v1/recipes/"+out.Recipe.ID, obj{"name": "Tomato Soup", "ingredients": []obj{{"note": "salt"}}}, nil)
	})

	t.Run("the picture is not needed", func(t *testing.T) {
		var out imported
		admin.want(201, "POST", byURL, obj{"url": web.URL + "/no-image"}, &out)
		if len(out.Warnings) != 0 || out.Recipe.Image != nil {
			t.Fatalf("no image: %v %+v", out.Warnings, out.Recipe.Image)
		}
		for _, path := range []string{"/broken-image", "/text-image", "/private-image"} {
			admin.want(201, "POST", byURL, obj{"url": web.URL + path}, &out)
			if !eq(out.Warnings, []string{"image_failed"}) || out.Recipe.Image != nil || len(out.Recipe.Ingredients) != 3 {
				t.Fatalf("%s: %v %+v", path, out.Warnings, out.Recipe.Image)
			}
		}
	})

	t.Run("a page without recipe data", func(t *testing.T) {
		var out imported
		admin.want(201, "POST", byURL, obj{"url": web.URL + "/title-only"}, &out)
		if !eq(out.Warnings, []string{"no_recipe_data"}) || out.Recipe.Name != "A nice page" || out.Recipe.Description != "About things" {
			t.Fatalf("stub: %v %+v", out.Warnings, out.Recipe)
		}
		if out.Recipe.Ingredients == nil || out.Recipe.Instructions == nil || len(out.Recipe.Ingredients) != 0 {
			t.Fatalf("stub lists: %+v", out.Recipe)
		}
		admin.want(422, "POST", byURL, obj{"url": web.URL + "/empty"}, nil)
	})

	t.Run("character sets", func(t *testing.T) {
		var out imported
		admin.want(201, "POST", byURL, obj{"url": web.URL + "/latin1"}, &out)
		if out.Recipe.Name != "Crème" || !eq(steps(out.Recipe), []string{"|Mélanger."}) {
			t.Fatalf("latin1: %q %q", out.Recipe.Name, steps(out.Recipe))
		}
	})

	t.Run("addresses that do not work", func(t *testing.T) {
		before := hits.Load()
		for _, bad := range []string{"tomato soup", "ftp://example.com/soup", "javascript:alert(1)", "file:///etc/passwd"} {
			admin.want(422, "POST", byURL, obj{"url": bad}, nil)
		}
		admin.want(422, "POST", byURL, obj{"url": ""}, nil)
		admin.want(422, "POST", byURL, obj{}, nil)
		// Addresses of the server's own network, also behind a redirect.
		port := web.URL[strings.LastIndex(web.URL, ":"):]
		// The test server allows 127.0.0.1 only, and it denies the name denied.test.
		for _, private := range []string{"http://[::1]" + port + "/soup", "http://169.254.169.254/latest/meta-data/", "http://10.0.0.1/", "http://0.0.0.0" + port + "/soup", "http://denied.test/soup"} {
			admin.want(422, "POST", byURL, obj{"url": private}, nil)
		}
		if hits.Load() != before {
			t.Fatal("a refused address was fetched")
		}
		admin.want(422, "POST", byURL, obj{"url": web.URL + "/to-private"}, nil)
		admin.want(422, "POST", byURL, obj{"url": web.URL + "/huge"}, nil)
		admin.want(502, "POST", byURL, obj{"url": web.URL + "/forbidden"}, nil)
		admin.want(502, "POST", byURL, obj{"url": web.URL + "/not-there"}, nil)
		// Nothing listens on port 1.
		admin.want(502, "POST", byURL, obj{"url": "http://127.0.0.1:1/soup"}, nil)
		newClient(t, e.url).want(401, "POST", byURL, obj{"url": web.URL + "/soup"}, nil)
	})

	t.Run("who can make tags", func(t *testing.T) {
		// Ann cannot edit reference data: she gets the tags that the group has, and no new ones.
		var page struct{ Items []named }
		var out imported
		body := fmt.Sprintf(importPage, "")
		body = strings.Replace(body, `"keywords":"soup, quick"`, `"keywords":"soup, brand new tag"`, 1)
		ann.want(201, "POST", byHTML, obj{"data": body, "importTags": true, "importCategories": true}, &out)
		if !eq(names(out.Recipe.Tags), []string{"Soup"}) || !eq(names(out.Recipe.Categories), []string{"Dinner"}) {
			t.Fatalf("ann: tags %v categories %v", names(out.Recipe.Tags), names(out.Recipe.Categories))
		}
		admin.want(200, "GET", "/api/v1/tags?q=brand", nil, &page)
		if len(page.Items) != 0 {
			t.Fatalf("ann made a tag: %+v", page.Items)
		}
		admin.want(201, "POST", byHTML, obj{"data": body, "importTags": true}, &out)
		if !eq(names(out.Recipe.Tags), []string{"Brand New Tag", "Soup"}) || len(out.Recipe.Categories) != 0 {
			t.Fatalf("admin: tags %v categories %v", names(out.Recipe.Tags), names(out.Recipe.Categories))
		}
		// The tag was not made a second time.
		admin.want(200, "GET", "/api/v1/tags?q=soup", nil, &page)
		if len(page.Items) != 1 {
			t.Fatalf("soup tags: %+v", page.Items)
		}
	})

	t.Run("from pasted text", func(t *testing.T) {
		var out imported
		before := hits.Load()
		admin.want(201, "POST", byHTML, obj{"data": fmt.Sprintf(importPage, ""), "url": "https://example.test/soup"}, &out)
		if out.Recipe.Name != "Tomato Soup" || out.Recipe.SourceURL != "https://example.test/soup" || len(out.Recipe.Ingredients) != 3 || len(out.Warnings) != 0 {
			t.Fatalf("html: %v %+v", out.Warnings, out.Recipe)
		}
		if hits.Load() != before {
			t.Fatal("pasted text does not fetch the page")
		}
		json := `{"@context":"https://schema.org","@type":"Recipe","name":"Salad","recipeIngredient":["1 onion"],"recipeInstructions":"Slice."}`
		admin.want(201, "POST", byHTML, obj{"data": json}, &out)
		if out.Recipe.Name != "Salad" || out.Recipe.SourceURL != "" || !eq(lines(out.Recipe), []string{"|1 onion|1 onion"}) || !eq(steps(out.Recipe), []string{"|Slice."}) {
			t.Fatalf("json: %+v", out.Recipe)
		}
		admin.want(422, "POST", byHTML, obj{"data": "   "}, nil)
		admin.want(422, "POST", byHTML, obj{"data": "just some words"}, nil)
		admin.want(422, "POST", byHTML, obj{"data": json, "url": "not an address"}, nil)
		admin.want(422, "POST", byHTML, obj{"data": json, "url": "javascript:alert(1)"}, nil)
		// A page of 2 MB is larger than the usual body limit, and it is accepted.
		big := fmt.Sprintf(importPage, "") + "<!--" + strings.Repeat("x", 2<<20) + "-->"
		admin.want(201, "POST", byHTML, obj{"data": big}, &out)
		if out.Recipe.Name != "Tomato Soup" {
			t.Fatalf("big: %+v", out.Recipe)
		}
	})

	t.Run("another group", func(t *testing.T) {
		var out imported
		eve.want(201, "POST", byURL, obj{"url": web.URL + "/no-image", "importTags": true}, &out)
		// Eve's group gets its own tags and its own slug.
		if out.Recipe.Slug != "tomato-soup" || !eq(names(out.Recipe.Tags), []string{"Quick", "Soup"}) {
			t.Fatalf("eve: %+v", out.Recipe)
		}
		admin.want(404, "GET", "/api/v1/recipes/"+out.Recipe.ID, nil, nil)
		var mine struct{ Items []named }
		admin.want(200, "GET", "/api/v1/tags?q=quick", nil, &mine)
		if len(mine.Items) != 1 || mine.Items[0].ID == out.Recipe.Tags[0].ID {
			t.Fatalf("tags crossed groups: %+v", mine.Items)
		}
	})
}
