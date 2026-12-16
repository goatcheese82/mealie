package server

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/sharing"
)

type shareLink struct {
	ID, RecipeID, URL string
	ExpiresAt         time.Time
	CreatedBy         *struct{ ID, Name string }
}

type sharedRecipe struct {
	ID, Name, Slug, Description string
	OwnerID                     *string
	CanEdit, CanDelete          bool
	Marks                       *struct{}
	Image                       *struct{ Original, Medium, Small string }
	Assets                      []struct{ ID, URL string }
	Ingredients                 []struct {
		Recipe *struct{ ID, Name, Slug string }
	}
	Instructions []struct{ Text string }
}

func settings(public bool) obj {
	return obj{"public": public, "showNutrition": true, "showAssets": true, "landscapeView": false, "disableComments": false, "locked": false}
}

// TestSharing checks the share links of recipes and the public pages of a
// group.
func TestSharing(t *testing.T) {
	e := newEnv(t, true)
	ben, benMe := e.setup(t, "ben") // admin, household Smiths
	ann, annMe := e.join(t, ben, "ann")
	eve := newClient(t, e.url) // another group
	eve.want(201, "POST", "/api/v1/auth/register", account("eve"), nil)
	var other struct{ ID string }
	ben.want(201, "POST", "/api/v1/groups/self/households", obj{"name": "Neighbors"}, &other)
	joe := e.otherHousehold(t, ben, other.ID, "joe") // the same group, a household that stays private
	anon := newClient(t, e.url)
	_, hasVips := exec.LookPath("vipsthumbnail")

	var who struct{ Group struct{ Slug string } }
	ben.want(200, "GET", "/api/v1/me", nil, &who)
	group := "/api/v1/public/groups/" + who.Group.Slug

	var dinner, secret struct{ ID string }
	ben.want(201, "POST", "/api/v1/tags", obj{"name": "Dinner"}, &dinner)
	ben.want(201, "POST", "/api/v1/tags", obj{"name": "Secret"}, &secret)

	// The stock is not public. The soup is public and uses the stock.
	var stock, soup, pie sharedRecipe
	ben.want(201, "POST", "/api/v1/recipes", obj{"name": "Stock", "settings": settings(false), "tagIds": []string{secret.ID}}, &stock)
	ben.want(201, "POST", "/api/v1/recipes", obj{"name": "Tomato soup", "tagIds": []string{dinner.ID}}, &soup)
	joe.want(201, "POST", "/api/v1/recipes", obj{"name": "Pie"}, &pie)
	var photo struct{ ID, URL string }
	if got := ben.upload("POST", "/api/v1/recipes/"+soup.ID+"/assets", nil, "step.jpg", testJPEG(t, 20, 20), &photo); got != 201 {
		t.Fatalf("upload photo: %d", got)
	}
	if hasVips == nil {
		if got := ben.upload("PUT", "/api/v1/recipes/"+soup.ID+"/image", nil, "soup.jpg", testJPEG(t, 200, 100), nil); got != 200 {
			t.Fatalf("upload image: %d", got)
		}
	}
	ben.want(200, "PUT", "/api/v1/recipes/"+soup.ID, obj{
		"name": "Tomato soup", "description": "See ![the pot](" + photo.URL + ").", "tagIds": []string{dinner.ID},
		"settings":     settings(true),
		"ingredients":  []obj{{"quantity": 1, "recipeId": stock.ID}, {"note": "tomatoes"}},
		"instructions": []obj{{"text": "Cook. ![step](" + photo.URL + ")"}},
	}, &soup)
	if hasVips == nil && soup.Image == nil {
		t.Fatal("the soup has no image")
	}

	status := func(c *client, path string) int {
		t.Helper()
		res, _ := c.fetch(path, nil)
		return res.StatusCode
	}

	t.Run("share links", func(t *testing.T) {
		const links = "/api/v1/share-links"
		var first, week shareLink
		before := time.Now()
		ann.want(201, "POST", links, obj{"recipeId": soup.ID}, &first)
		token, found := strings.CutPrefix(first.URL, testBaseURL+"/shared/")
		if !found || len(token) < 40 || first.RecipeID != soup.ID || first.CreatedBy == nil || first.CreatedBy.ID != annMe.ID || first.CreatedBy.Name != "Ann" {
			t.Fatalf("link: %+v", first)
		}
		if d := first.ExpiresAt.Sub(before); d < 30*24*time.Hour-2*time.Hour || d > 30*24*time.Hour+2*time.Hour {
			t.Errorf("a link without days ends after %v, want 30 days", d)
		}
		ann.want(201, "POST", links, obj{"recipeId": soup.ID, "days": 7}, &week)
		if d := week.ExpiresAt.Sub(before); d < 7*24*time.Hour-2*time.Hour || d > 7*24*time.Hour+2*time.Hour {
			t.Errorf("a link for 7 days ends after %v", d)
		}
		ann.want(422, "POST", links, obj{"recipeId": soup.ID, "days": 366}, nil)
		ann.want(422, "POST", links, obj{"recipeId": soup.ID, "days": -1}, nil)
		anon.want(401, "POST", links, obj{"recipeId": soup.ID}, nil)
		eve.want(404, "POST", links, obj{"recipeId": soup.ID}, nil)
		anon.want(401, "GET", links+"?recipeId="+soup.ID, nil, nil)
		eve.want(404, "GET", links+"?recipeId="+soup.ID, nil, nil)
		ann.want(422, "GET", links, nil, nil)

		// A person of another household of the group reads the links.
		var list struct{ Items []shareLink }
		joe.want(200, "GET", links+"?recipeId="+soup.ID, nil, &list)
		if len(list.Items) != 2 || list.Items[0].ID != first.ID || list.Items[1].ID != week.ID || list.Items[0].URL != first.URL {
			t.Fatalf("links: %+v", list.Items)
		}

		// The link shows the recipe to a person who is not signed in,
		// also when the household is private.
		shared := "/api/v1/shared/" + token
		var got struct {
			Recipe    sharedRecipe
			ExpiresAt time.Time
			ExportURL string
		}
		res, _ := anon.fetch(shared, nil)
		if res.StatusCode != 200 || res.Header.Get("Cache-Control") != "private, no-store" || res.Header.Get("Referrer-Policy") != "no-referrer" || res.Header.Get("X-Robots-Tag") != "noindex" {
			t.Fatalf("shared recipe: %d %v", res.StatusCode, res.Header)
		}
		anon.want(200, "GET", shared, nil, &got)
		r := got.Recipe
		if r.ID != soup.ID || r.Name != "Tomato soup" || r.CanEdit || r.CanDelete || r.OwnerID != nil || r.Marks != nil || !got.ExpiresAt.Equal(first.ExpiresAt) {
			t.Fatalf("shared recipe: %+v", got)
		}
		// The addresses of the files have the token, also in the text.
		asset := shared + "/assets/" + photo.ID
		if len(r.Assets) != 1 || r.Assets[0].URL != asset || r.Description != "See ![the pot]("+asset+")." || r.Instructions[0].Text != "Cook. ![step]("+asset+")" {
			t.Errorf("addresses: %+v %q %q", r.Assets, r.Description, r.Instructions[0].Text)
		}
		// The stock is another recipe: its name stays, and its link goes.
		if ref := r.Ingredients[0].Recipe; ref == nil || ref.Name != "Stock" || ref.Slug != "" {
			t.Errorf("ingredient recipe: %+v", ref)
		}
		if res, data := anon.fetch(asset, nil); res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/jpeg" || len(data) == 0 ||
			res.Header.Get("Referrer-Policy") != "no-referrer" || !strings.Contains(res.Header.Get("Content-Security-Policy"), "sandbox") {
			t.Errorf("shared asset: %d %v", res.StatusCode, res.Header)
		}
		if hasVips == nil {
			if r.Image == nil || !strings.HasPrefix(r.Image.Small, shared+"/images/small.webp") {
				t.Fatalf("shared image: %+v", r.Image)
			}
			if res, data := anon.fetch(r.Image.Small, nil); res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/webp" || len(data) == 0 {
				t.Errorf("shared image: %d", res.StatusCode)
			}
		} else if got := status(anon, shared+"/images/small.webp"); got != 404 {
			t.Errorf("image of a recipe without one: %d", got)
		}
		if got.ExportURL != shared+"/export/recipe.zip" {
			t.Errorf("export address: %q", got.ExportURL)
		}
		if res, data := anon.fetch(got.ExportURL, nil); res.StatusCode != 200 || res.Header.Get("Content-Type") != "application/zip" || !strings.HasPrefix(string(data), "PK") {
			t.Errorf("shared export: %d %v", res.StatusCode, res.Header)
		}
		if res, data := anon.fetch(shared+"/export/recipe.json", nil); res.StatusCode != 200 || !strings.Contains(string(data), "Tomato soup") {
			t.Errorf("shared export as JSON: %d", res.StatusCode)
		}
		// The link is for one recipe, and it gives nothing else.
		for _, path := range []string{
			"/api/v1/shared/" + strings.Repeat("x", len(token)), "/api/v1/shared/short", shared + "/assets/" + stock.ID,
			shared + "/images/large.webp",
		} {
			if got := status(anon, path); got != 404 && got != 422 {
				t.Errorf("%s: status %d", path, got)
			}
		}
		if got := status(anon, "/api/v1/recipes/"+soup.ID); got != 401 {
			t.Errorf("the recipe without the link: %d", got)
		}
		if got := status(anon, photo.URL); got != 401 {
			t.Errorf("the file without the link: %d", got)
		}

		// A link that has ended does not work, and the server deletes it.
		weekToken := strings.TrimPrefix(week.URL, testBaseURL+"/shared/")
		anon.want(200, "GET", "/api/v1/shared/"+weekToken, nil, nil)
		if _, err := e.pool.Exec(context.Background(), `UPDATE recipe_share_links SET expires_at = now() - interval '1 second' WHERE id = $1`, week.ID); err != nil {
			t.Fatal(err)
		}
		anon.want(404, "GET", "/api/v1/shared/"+weekToken, nil, nil)
		if got := status(anon, "/api/v1/shared/"+weekToken+"/assets/"+photo.ID); got != 404 {
			t.Errorf("file of a link that has ended: %d", got)
		}
		var after struct{ Items []shareLink }
		ben.want(200, "GET", links+"?recipeId="+soup.ID, nil, &after)
		if len(after.Items) != 1 || after.Items[0].ID != first.ID {
			t.Errorf("links after one ended: %+v", after.Items)
		}
		svc := sharing.New(e.pool, nil)
		if n, err := svc.PurgeExpired(context.Background()); err != nil || n != 1 {
			t.Errorf("purge: %d %v", n, err)
		}

		// A recipe can have 20 links.
		for i := 1; i < sharing.MaxLinks; i++ {
			ben.want(201, "POST", links, obj{"recipeId": soup.ID, "days": 1}, nil)
		}
		ben.want(409, "POST", links, obj{"recipeId": soup.ID}, nil)
		ben.want(201, "POST", links, obj{"recipeId": stock.ID}, nil)

		// Delete: the address stops at once.
		anon.want(401, "DELETE", links+"/"+first.ID, nil, nil)
		eve.want(404, "DELETE", links+"/"+first.ID, nil, nil)
		anon.want(200, "GET", shared, nil, nil)
		joe.want(204, "DELETE", links+"/"+first.ID, nil, nil)
		joe.want(404, "DELETE", links+"/"+first.ID, nil, nil)
		anon.want(404, "GET", shared, nil, nil)

		// The links of a recipe go with the recipe.
		var gone sharedRecipe
		ben.want(201, "POST", "/api/v1/recipes", obj{"name": "Gone"}, &gone)
		var last shareLink
		ben.want(201, "POST", links, obj{"recipeId": gone.ID}, &last)
		ben.want(204, "DELETE", "/api/v1/recipes/"+gone.ID, nil, nil)
		anon.want(404, "GET", strings.Replace(last.URL, testBaseURL, "/api/v1", 1), nil, nil)
	})

	household := func(private bool) {
		t.Helper()
		ben.want(200, "PUT", "/api/v1/households/self", obj{"name": benMe.Household.Name, "private": private, "lockRecipeEdits": false, "firstDayOfWeek": 0}, nil)
	}
	names := func(c *client, path string) string {
		t.Helper()
		var out struct{ Items []struct{ Name string } }
		c.want(200, "GET", path, nil, &out)
		list := []string{}
		for _, r := range out.Items {
			list = append(list, r.Name)
		}
		return strings.Join(list, ", ")
	}

	t.Run("public pages", func(t *testing.T) {
		// All households are private: the group has no public pages.
		for _, path := range []string{group, group + "/recipes", group + "/recipes/" + soup.Slug} {
			anon.want(404, "GET", path, nil, nil)
			ben.want(404, "GET", path, nil, nil)
		}
		if got := status(anon, photo.URL); got != 401 {
			t.Errorf("file of a recipe of a private household: %d", got)
		}

		var quick, hidden, theirs struct{ ID, Slug string }
		ben.want(201, "POST", "/api/v1/cookbooks", obj{"name": "Dinners", "description": "For the evening", "public": true, "filter": `tags.slug = "dinner"`}, &quick)
		ben.want(201, "POST", "/api/v1/cookbooks", obj{"name": "Hidden"}, &hidden)
		joe.want(201, "POST", "/api/v1/cookbooks", obj{"name": "Theirs", "public": true}, &theirs)
		ben.want(201, "POST", "/api/v1/recipes", obj{"name": "Bread"}, nil)

		household(false)
		var g struct {
			Name, Slug string
			Households []struct{ ID, Name, Slug string }
			Cookbooks  []struct{ ID, Name, Slug, Description, Household string }
			Tags       []struct{ ID, Name, Slug string }
			Categories []struct{ ID string }
			Tools      []struct{ ID string }
		}
		anon.want(200, "GET", group, nil, &g)
		if g.Name != "Home" || g.Slug != who.Group.Slug || len(g.Households) != 1 || g.Households[0].ID != benMe.Household.ID || g.Households[0].Name != "Smiths" {
			t.Fatalf("group: %+v", g)
		}
		// The cookbook of the private household, the cookbook that is not
		// public and the tag of the recipe that is not public stay out.
		if len(g.Cookbooks) != 1 || g.Cookbooks[0].ID != quick.ID || g.Cookbooks[0].Description != "For the evening" || g.Cookbooks[0].Household != "Smiths" {
			t.Errorf("cookbooks: %+v", g.Cookbooks)
		}
		if len(g.Tags) != 1 || g.Tags[0].ID != dinner.ID || g.Tags[0].Slug != "dinner" || g.Categories == nil || g.Tools == nil {
			t.Errorf("tags: %+v", g.Tags)
		}
		anon.want(404, "GET", "/api/v1/public/groups/nobody", nil, nil)

		// The list has the public recipes of the households that are not
		// private: not the stock, and not the pie of the neighbors.
		if got := names(anon, group+"/recipes"); got != "Bread, Tomato soup" {
			t.Errorf("public recipes: %s", got)
		}
		if got := names(eve, group+"/recipes?q=soup"); got != "Tomato soup" {
			t.Errorf("search: %s", got)
		}
		if got := names(anon, group+"/recipes?filter="+`tags.slug+%3D+"dinner"`); got != "Tomato soup" {
			t.Errorf("filter: %s", got)
		}
		if got := names(anon, group+"/recipes?filter="+`tags.slug+%3D+"secret"`); got != "" {
			t.Errorf("filter with the tag of the stock: %s", got)
		}
		if got := names(anon, group+"/recipes?cookbook="+quick.Slug); got != "Tomato soup" {
			t.Errorf("cookbook: %s", got)
		}
		if got := names(anon, group+"/recipes?cookbook="+quick.ID+"&sort=name&order=desc&limit=1"); got != "Tomato soup" {
			t.Errorf("cookbook by id: %s", got)
		}
		anon.want(404, "GET", group+"/recipes?cookbook="+hidden.Slug, nil, nil)
		anon.want(404, "GET", group+"/recipes?cookbook="+theirs.Slug, nil, nil)
		// A visitor is no person: the fields about one person are refused.
		for _, f := range []string{"favorite+%3D+true", "myRating+>+3", "lastMade+IS+NULL", `ownerId+%3D+"` + benMe.ID + `"`, "public+%3D+false"} {
			anon.want(422, "GET", group+"/recipes?filter="+f, nil, nil)
		}
		anon.want(422, "GET", group+"/recipes?sort=lastMade", nil, nil)
		var page struct {
			Items      []sharedRecipe
			NextCursor string
		}
		anon.want(200, "GET", group+"/recipes?limit=1", nil, &page)
		if len(page.Items) != 1 || page.Items[0].Name != "Bread" || page.NextCursor == "" || page.Items[0].OwnerID != nil || page.Items[0].Marks != nil {
			t.Fatalf("first page: %+v", page)
		}
		if got := names(anon, group+"/recipes?limit=1&cursor="+page.NextCursor); got != "Tomato soup" {
			t.Errorf("second page: %s", got)
		}

		// One recipe.
		var got sharedRecipe
		anon.want(200, "GET", group+"/recipes/"+soup.Slug, nil, &got)
		if got.ID != soup.ID || got.CanEdit || got.CanDelete || got.OwnerID != nil || got.Marks != nil || len(got.Assets) != 1 || got.Assets[0].URL != photo.URL {
			t.Fatalf("public recipe: %+v", got)
		}
		if ref := got.Ingredients[0].Recipe; ref == nil || ref.Name != "Stock" || ref.Slug != "" {
			t.Errorf("ingredient recipe that is not public: %+v", ref)
		}
		// Ben can edit the soup, but the public page is the same for all.
		var bens sharedRecipe
		ben.want(200, "GET", group+"/recipes/"+soup.Slug, nil, &bens)
		if bens.CanEdit || bens.CanDelete {
			t.Errorf("public recipe for its owner: %+v", bens)
		}
		anon.want(404, "GET", group+"/recipes/"+stock.Slug, nil, nil)
		anon.want(404, "GET", group+"/recipes/"+pie.Slug, nil, nil)
		anon.want(404, "GET", group+"/recipes/nothing", nil, nil)

		// The files of a public recipe need no sign-in. The files of the
		// other recipes do.
		if res, _ := anon.fetch(photo.URL, nil); res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/jpeg" {
			t.Errorf("file of a public recipe: %d", res.StatusCode)
		}
		if got := status(eve, photo.URL); got != 200 {
			t.Errorf("file of a public recipe for a person of another group: %d", got)
		}
		if hasVips == nil {
			if got := status(anon, got.Image.Medium); got != 200 {
				t.Errorf("image of a public recipe: %d", got)
			}
		}
		var card struct{ URL string }
		if got := ben.upload("POST", "/api/v1/recipes/"+stock.ID+"/assets", nil, "card.pdf", []byte("%PDF-1.7"), &card); got != 201 {
			t.Fatalf("upload: %d", got)
		}
		if got := status(anon, card.URL); got != 401 {
			t.Errorf("file of a recipe that is not public: %d", got)
		}
		if got := status(eve, card.URL); got != 404 {
			t.Errorf("file of a recipe that is not public for another group: %d", got)
		}
		if got := status(joe, card.URL); got != 200 {
			t.Errorf("file of a recipe that is not public for the group: %d", got)
		}
		// Nothing else opens without a sign-in.
		for _, path := range []string{"/api/v1/recipes", "/api/v1/recipes/" + soup.ID, "/api/v1/recipes/slug/" + soup.Slug, "/api/v1/cookbooks", "/api/v1/comments?recipeId=" + soup.ID, "/api/v1/timeline", "/api/v1/recipes/" + soup.ID + "/export/recipe.zip"} {
			if got := status(anon, path); got != 401 {
				t.Errorf("%s without a sign-in: %d", path, got)
			}
		}

		// When the stock is public, the soup links to it.
		ben.want(200, "PUT", "/api/v1/recipes/"+stock.ID, obj{"name": "Stock", "settings": settings(true), "tagIds": []string{secret.ID}}, nil)
		var linked sharedRecipe
		anon.want(200, "GET", group+"/recipes/"+soup.Slug, nil, &linked)
		if ref := linked.Ingredients[0].Recipe; ref == nil || ref.Slug != stock.Slug {
			t.Errorf("ingredient recipe that is public: %+v", ref)
		}
		if got := names(anon, group+"/recipes"); got != "Bread, Stock, Tomato soup" {
			t.Errorf("public recipes: %s", got)
		}

		// A visitor cannot write.
		anon.want(401, "PUT", "/api/v1/recipes/"+soup.ID, obj{"name": "Mine"}, nil)
		anon.want(401, "DELETE", "/api/v1/recipes/"+soup.ID, nil, nil)
		if got := anon.upload("PUT", "/api/v1/recipes/"+soup.ID+"/image", nil, "x.jpg", testJPEG(t, 10, 10), nil); got != 401 {
			t.Errorf("upload without a sign-in: %d", got)
		}

		// The recipe finder of the public pages.
		food := func(name string) string {
			t.Helper()
			var f struct{ ID string }
			ben.want(201, "POST", "/api/v1/foods", obj{"name": name}, &f)
			return f.ID
		}
		tomato, bones, saffron := food("tomato"), food("bones"), food("saffron")
		ben.want(200, "PUT", "/api/v1/recipes/"+soup.ID, obj{
			"name": "Tomato soup", "tagIds": []string{dinner.ID}, "settings": settings(true),
			"ingredients": []obj{{"quantity": 1, "recipeId": stock.ID}, {"foodId": tomato}},
		}, nil)
		ben.want(200, "PUT", "/api/v1/recipes/"+stock.ID, obj{
			"name": "Stock", "settings": settings(true), "tagIds": []string{secret.ID},
			"ingredients": []obj{{"foodId": bones}, {"foodId": tomato}},
		}, nil)
		// Saffron is only in a recipe that is not public. The pie is of a
		// private household.
		ben.want(201, "POST", "/api/v1/recipes", obj{"name": "Paella", "settings": settings(false), "ingredients": []obj{{"foodId": saffron}, {"foodId": tomato}}}, nil)
		joe.want(200, "PUT", "/api/v1/recipes/"+pie.ID, obj{"name": "Pie", "ingredients": []obj{{"foodId": tomato}}}, nil)
		if got := names(anon, group+"/foods"); got != "bones, tomato" {
			t.Errorf("public foods: %s", got)
		}
		type suggestion struct {
			Recipe       sharedRecipe
			MissingFoods []struct{ ID, Name string }
		}
		suggest := func(query string) []suggestion {
			t.Helper()
			var out struct{ Items []suggestion }
			anon.want(200, "GET", group+"/suggestions?"+query, nil, &out)
			return out.Items
		}
		found := suggest("foodIds=" + tomato)
		if len(found) != 2 || found[0].Recipe.Name != "Tomato soup" || len(found[0].MissingFoods) != 0 || found[0].Recipe.OwnerID != nil ||
			found[1].Recipe.Name != "Stock" || len(found[1].MissingFoods) != 1 || found[1].MissingFoods[0].ID != bones {
			t.Errorf("public finder: %+v", found)
		}
		if found := suggest("maxMissingFoods=0&foodIds=" + tomato); len(found) != 1 || found[0].Recipe.Name != "Tomato soup" {
			t.Errorf("public finder with nothing missing: %+v", found)
		}
		// A visitor has nothing on hand, also when the household has.
		ben.want(200, "PUT", "/api/v1/foods/"+tomato+"/on-hand", obj{"onHand": true}, nil)
		if found := suggest("includeFoodsOnHand=true"); len(found) != 0 {
			t.Errorf("public finder without foods: %+v", found)
		}
		anon.want(422, "GET", group+"/suggestions?foodIds="+tomato+"&filter=favorite+%3D+true", nil, nil)
		anon.want(404, "GET", "/api/v1/public/groups/nobody/foods", nil, nil)
		anon.want(404, "GET", "/api/v1/public/groups/nobody/suggestions?foodIds="+tomato, nil, nil)

		// Private again: all of it is gone.
		household(true)
		for _, path := range []string{group, group + "/recipes", group + "/recipes/" + soup.Slug, group + "/foods", group + "/suggestions?foodIds=" + tomato} {
			anon.want(404, "GET", path, nil, nil)
		}
		if got := status(anon, photo.URL); got != 401 {
			t.Errorf("file after the household is private again: %d", got)
		}
	})

	t.Run("a visitor in the recipe service", func(t *testing.T) {
		// The services refuse a visitor who writes, also without the API.
		svc := recipes.NewService(e.pool, nil, nil)
		visitor := recipes.Visitor(mustUUID(t, benMe.Group.ID))
		if _, err := svc.Update(context.Background(), visitor, mustUUID(t, soup.ID), recipes.Input{Name: "Mine"}); err == nil {
			t.Error("a visitor changed a recipe")
		}
		if err := svc.Delete(context.Background(), visitor, mustUUID(t, soup.ID)); err == nil {
			t.Error("a visitor deleted a recipe")
		}
	})
}
