package server

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"
)

type marks struct {
	Rating      *float64
	RatingCount int
	MyRating    *float64
	Favorite    bool
	LastMade    *time.Time
	TimesMade   int
}

// text shows marks in one line, for comparisons.
func (m marks) text() string {
	num := func(f *float64) string {
		if f == nil {
			return "-"
		}
		return fmt.Sprint(*f)
	}
	return fmt.Sprintf("avg %s of %d, mine %s, favorite %t, made %d", num(m.Rating), m.RatingCount, num(m.MyRating), m.Favorite, m.TimesMade)
}

type comment struct {
	ID, RecipeID, Text string
	User               *struct{ ID, Name string }
	CanEdit, CanDelete bool
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

type timelineEvent struct {
	ID, Kind, Meal, Message string
	Recipe                  struct{ ID, Name, Slug string }
	Household               struct{ ID, Name string }
	User                    *struct{ ID, Name string }
	HappenedAt              time.Time
	CanEdit                 bool
}

func TestSocial(t *testing.T) {
	e := newEnv(t, true)
	ben, benMe := e.setup(t, "ben")     // admin
	ann, annMe := e.join(t, ben, "ann") // the same household, not an admin
	eve := newClient(t, e.url)          // another group
	eve.want(201, "POST", "/api/v1/auth/register", account("eve"), nil)
	var other struct{ ID string }
	ben.want(201, "POST", "/api/v1/groups/self/households", obj{"name": "Neighbors"}, &other)
	joe := e.otherHousehold(t, ben, other.ID, "joe") // the same group, another household
	anon := newClient(t, e.url)

	create := func(c *client, name string) string {
		t.Helper()
		var out struct{ ID string }
		c.want(201, "POST", "/api/v1/recipes", obj{"name": name}, &out)
		return out.ID
	}
	soup := create(ben, "Tomato soup")
	stew := create(ben, "Bean stew")
	pie := create(joe, "Joe's pie")
	salad := create(eve, "Eve's salad")

	marksOf := func(c *client, id string) marks {
		t.Helper()
		var out struct{ Marks *marks }
		c.want(200, "GET", "/api/v1/recipes/"+id, nil, &out)
		if out.Marks == nil {
			t.Fatalf("recipe %s has no marks", id)
		}
		return *out.Marks
	}
	mark := func(c *client, status int, method, path string, body any) marks {
		t.Helper()
		var out marks
		c.want(status, method, path, body, &out)
		return out
	}
	// names gives the names of a recipe list, in the order of the answer.
	names := func(c *client, query url.Values) string {
		t.Helper()
		var out struct{ Items []struct{ Name string } }
		c.want(200, "GET", "/api/v1/recipes?"+query.Encode(), nil, &out)
		got := make([]string, len(out.Items))
		for i, r := range out.Items {
			got[i] = r.Name
		}
		return strings.Join(got, ", ")
	}
	where := func(filter string) url.Values { return url.Values{"filter": {filter}} }
	sorted := func(sort, order string) url.Values { return url.Values{"sort": {sort}, "order": {order}} }
	check := func(t *testing.T, what, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s:\n got  %s\n want %s", what, got, want)
		}
	}

	t.Run("sign-in is necessary", func(t *testing.T) {
		for _, call := range []struct {
			method, path string
			body         any
		}{
			{"PUT", "/api/v1/recipes/" + soup + "/rating", obj{"rating": 3}}, {"DELETE", "/api/v1/recipes/" + soup + "/rating", nil},
			{"PUT", "/api/v1/recipes/" + soup + "/favorite", nil}, {"DELETE", "/api/v1/recipes/" + soup + "/favorite", nil},
			{"GET", "/api/v1/comments?recipeId=" + soup, nil}, {"POST", "/api/v1/recipes/" + soup + "/comments", obj{"text": "x"}},
			{"PUT", "/api/v1/comments/" + soup, obj{"text": "x"}}, {"DELETE", "/api/v1/comments/" + soup, nil},
			{"GET", "/api/v1/timeline", nil}, {"POST", "/api/v1/recipes/" + soup + "/timeline", obj{"kind": "made"}},
			{"PUT", "/api/v1/timeline/" + soup, obj{}}, {"DELETE", "/api/v1/timeline/" + soup, nil},
		} {
			anon.want(401, call.method, call.path, call.body, nil)
		}
	})

	t.Run("ratings", func(t *testing.T) {
		check(t, "a new recipe", marksOf(ben, soup).text(), "avg - of 0, mine -, favorite false, made 0")
		check(t, "the first rating", mark(ben, 200, "PUT", "/api/v1/recipes/"+soup+"/rating", obj{"rating": 4}).text(),
			"avg 4 of 1, mine 4, favorite false, made 0")
		check(t, "the second rating", mark(ann, 200, "PUT", "/api/v1/recipes/"+soup+"/rating", obj{"rating": 4.5}).text(),
			"avg 4.25 of 2, mine 4.5, favorite false, made 0")
		// A second rating of one person takes the place of the first.
		check(t, "a new rating", mark(ann, 200, "PUT", "/api/v1/recipes/"+soup+"/rating", obj{"rating": 5}).text(),
			"avg 4.5 of 2, mine 5, favorite false, made 0")
		// Another household of the group sees the average, and has no rating of its own.
		check(t, "another household", marksOf(joe, soup).text(), "avg 4.5 of 2, mine -, favorite false, made 0")
		mark(joe, 200, "PUT", "/api/v1/recipes/"+pie+"/rating", obj{"rating": 2})
		mark(ben, 200, "PUT", "/api/v1/recipes/"+pie+"/rating", obj{"rating": 1})

		for _, bad := range []any{0, 0.25, 4.3, 5.5, -1, "four"} {
			ben.want(422, "PUT", "/api/v1/recipes/"+soup+"/rating", obj{"rating": bad}, nil)
		}
		ben.want(422, "PUT", "/api/v1/recipes/"+soup+"/rating", obj{}, nil)
		// Another group does not know the recipe.
		eve.want(404, "PUT", "/api/v1/recipes/"+soup+"/rating", obj{"rating": 1}, nil)
		eve.want(404, "DELETE", "/api/v1/recipes/"+soup+"/rating", nil, nil)
		check(t, "after the bad requests", marksOf(ben, soup).text(), "avg 4.5 of 2, mine 4, favorite false, made 0")

		// The list has the marks too.
		var list struct {
			Items []struct {
				Name  string
				Marks *marks
			}
		}
		ben.want(200, "GET", "/api/v1/recipes", nil, &list)
		got := []string{}
		for _, r := range list.Items {
			if r.Marks == nil {
				t.Fatalf("%s has no marks in the list", r.Name)
			}
			got = append(got, r.Name+": "+r.Marks.text())
		}
		check(t, "the list", strings.Join(got, "\n"), strings.Join([]string{
			"Bean stew: avg - of 0, mine -, favorite false, made 0",
			"Joe's pie: avg 1.5 of 2, mine 1, favorite false, made 0",
			"Tomato soup: avg 4.5 of 2, mine 4, favorite false, made 0",
		}, "\n"))

		check(t, "rating >= 4", names(ben, where("rating >= 4")), "Tomato soup")
		check(t, "rating < 4", names(ben, where("rating < 4")), "Joe's pie")
		check(t, "no rating", names(ben, where("rating IS NULL")), "Bean stew")
		check(t, "my rating", names(ben, where("myRating = 4")), "Tomato soup")
		check(t, "my rating, ann", names(ann, where("myRating IS NOT NULL")), "Tomato soup")
		check(t, "my rating, joe", names(joe, where("myRating <= 2")), "Joe's pie")
		check(t, "best first", names(ben, sorted("rating", "desc")), "Tomato soup, Joe's pie, Bean stew")
		check(t, "worst first", names(ben, sorted("rating", "asc")), "Bean stew, Joe's pie, Tomato soup")
		// The pages of a sorted list have each recipe one time.
		var page struct {
			Items      []struct{ Name string }
			NextCursor string
		}
		ben.want(200, "GET", "/api/v1/recipes?sort=rating&order=desc&limit=2", nil, &page)
		first := page.Items[0].Name + ", " + page.Items[1].Name
		var rest struct{ Items []struct{ Name string } }
		ben.want(200, "GET", "/api/v1/recipes?sort=rating&order=desc&limit=2&cursor="+page.NextCursor, nil, &rest)
		if len(rest.Items) != 1 {
			t.Fatalf("second page has %d recipes", len(rest.Items))
		}
		check(t, "two pages", first+", "+rest.Items[0].Name, "Tomato soup, Joe's pie, Bean stew")

		check(t, "rating taken away", mark(ann, 200, "DELETE", "/api/v1/recipes/"+soup+"/rating", nil).text(),
			"avg 4 of 1, mine -, favorite false, made 0")
		// A second time changes nothing.
		check(t, "taken away again", mark(ann, 200, "DELETE", "/api/v1/recipes/"+soup+"/rating", nil).text(),
			"avg 4 of 1, mine -, favorite false, made 0")
	})

	t.Run("favorites", func(t *testing.T) {
		check(t, "favorite", mark(ann, 200, "PUT", "/api/v1/recipes/"+soup+"/favorite", nil).text(),
			"avg 4 of 1, mine -, favorite true, made 0")
		mark(ann, 200, "PUT", "/api/v1/recipes/"+soup+"/favorite", nil)
		mark(ann, 200, "PUT", "/api/v1/recipes/"+pie+"/favorite", nil)
		mark(ben, 200, "PUT", "/api/v1/recipes/"+stew+"/favorite", nil)
		// A favorite keeps the rating, and a rating keeps the favorite.
		check(t, "favorite with a rating", marksOf(ben, stew).text(), "avg - of 0, mine -, favorite true, made 0")
		mark(ben, 200, "PUT", "/api/v1/recipes/"+stew+"/rating", obj{"rating": 3})
		check(t, "rating with a favorite", marksOf(ben, stew).text(), "avg 3 of 1, mine 3, favorite true, made 0")
		mark(ben, 200, "DELETE", "/api/v1/recipes/"+stew+"/rating", nil)
		check(t, "favorite without a rating", marksOf(ben, stew).text(), "avg - of 0, mine -, favorite true, made 0")

		// Each person has their own favorites.
		check(t, "favorites of ann", names(ann, where("favorite = true")), "Joe's pie, Tomato soup")
		check(t, "favorites of ben", names(ben, where("favorite = true")), "Bean stew")
		check(t, "favorites of joe", names(joe, where("favorite = true")), "")
		check(t, "not a favorite of ann", names(ann, where("favorite = false")), "Bean stew")
		check(t, "favorites and a second condition", names(ann, where(`favorite = true AND name LIKE "%soup%"`)), "Tomato soup")
		// The people of the group can ask for the favorites of another person.
		check(t, "favorites of ann, for ben", names(ben, where("favoritedBy.id IN ["+annMe.ID+"]")), "Joe's pie, Tomato soup")
		check(t, "favorites of two people", names(joe, where("favoritedBy.id IN ["+annMe.ID+", "+benMe.ID+"]")),
			"Bean stew, Joe's pie, Tomato soup")
		check(t, "nobody's favorite", names(ben, where("favoritedBy.id IS NULL")), "")
		check(t, "not a favorite of ann, for ben", names(ben, where("favoritedBy.id != "+annMe.ID)), "Bean stew")
		// A cookbook with this filter is "my favorites" for each reader.
		var book struct{ Slug string }
		ben.want(201, "POST", "/api/v1/cookbooks", obj{"name": "Favorites", "filter": "favorite = true"}, &book)
		check(t, "cookbook, ann", names(ann, url.Values{"cookbook": {book.Slug}}), "Joe's pie, Tomato soup")
		check(t, "cookbook, ben", names(ben, url.Values{"cookbook": {book.Slug}}), "Bean stew")

		check(t, "not a favorite any more", mark(ann, 200, "DELETE", "/api/v1/recipes/"+pie+"/favorite", nil).text(),
			"avg 1.5 of 2, mine -, favorite false, made 0")
		mark(ann, 200, "DELETE", "/api/v1/recipes/"+pie+"/favorite", nil)
		check(t, "favorites of ann, after", names(ann, where("favorite = true")), "Tomato soup")
		eve.want(404, "PUT", "/api/v1/recipes/"+soup+"/favorite", nil, nil)
		ben.want(404, "PUT", "/api/v1/recipes/"+salad+"/favorite", nil, nil)
	})

	comments := func(c *client, recipe string) []comment {
		t.Helper()
		var out struct{ Items []comment }
		c.want(200, "GET", "/api/v1/comments?recipeId="+recipe, nil, &out)
		return out.Items
	}
	say := func(c *client, status int, method, path, text string) comment {
		t.Helper()
		var out comment
		c.want(status, method, path, obj{"text": text}, &out)
		return out
	}
	texts := func(items []comment) string {
		out := make([]string, len(items))
		for i, c := range items {
			who := "(deleted)"
			if c.User != nil {
				who = c.User.Name
			}
			out[i] = fmt.Sprintf("%s: %s [edit %t, delete %t]", who, c.Text, c.CanEdit, c.CanDelete)
		}
		return strings.Join(out, "\n")
	}

	t.Run("comments", func(t *testing.T) {
		if got := comments(ben, soup); len(got) != 0 {
			t.Fatalf("a new recipe has %d comments", len(got))
		}
		first := say(ann, 201, "POST", "/api/v1/recipes/"+soup+"/comments", "  More salt next time.\r\n\r\nAnd less water.  ")
		check(t, "the text is clean", first.Text, "More salt next time.\n\nAnd less water.")
		if first.User == nil || first.User.ID != annMe.ID || first.User.Name != "Ann" || first.RecipeID != soup {
			t.Errorf("the comment is %+v", first)
		}
		second := say(joe, 201, "POST", "/api/v1/recipes/"+soup+"/comments", "We liked it.")
		say(ben, 201, "POST", "/api/v1/recipes/"+soup+"/comments", "Good.")

		// The oldest is first. The writer changes, the writer and the admin delete.
		check(t, "as ann", texts(comments(ann, soup)), strings.Join([]string{
			"Ann: More salt next time.\n\nAnd less water. [edit true, delete true]",
			"joe: We liked it. [edit false, delete false]",
			"Ben: Good. [edit false, delete false]",
		}, "\n"))
		check(t, "as ben", texts(comments(ben, soup)), strings.Join([]string{
			"Ann: More salt next time.\n\nAnd less water. [edit false, delete true]",
			"joe: We liked it. [edit false, delete true]",
			"Ben: Good. [edit true, delete true]",
		}, "\n"))
		if got := comments(ben, stew); len(got) != 0 {
			t.Errorf("the other recipe has %d comments", len(got))
		}

		changed := say(ann, 200, "PUT", "/api/v1/comments/"+first.ID, "More salt.")
		if changed.Text != "More salt." || !changed.UpdatedAt.After(changed.CreatedAt) || !changed.CreatedAt.Equal(first.CreatedAt) {
			t.Errorf("the changed comment is %+v", changed)
		}
		// Not the writer: no change, also not for the admin.
		say(ben, 403, "PUT", "/api/v1/comments/"+first.ID, "No salt.")
		say(joe, 403, "PUT", "/api/v1/comments/"+first.ID, "No salt.")
		joe.want(403, "DELETE", "/api/v1/comments/"+first.ID, nil, nil)
		ann.want(403, "DELETE", "/api/v1/comments/"+second.ID, nil, nil)

		for _, bad := range []string{"", "   \n ", strings.Repeat("x", 5001)} {
			say(ann, 422, "POST", "/api/v1/recipes/"+soup+"/comments", bad)
			say(ann, 422, "PUT", "/api/v1/comments/"+first.ID, bad)
		}
		say(ann, 201, "POST", "/api/v1/recipes/"+stew+"/comments", strings.Repeat("é", 5000))
		ann.want(422, "GET", "/api/v1/comments", nil, nil)
		ann.want(422, "GET", "/api/v1/comments?recipeId=soup", nil, nil)

		// Another group.
		eve.want(404, "GET", "/api/v1/comments?recipeId="+soup, nil, nil)
		say(eve, 404, "POST", "/api/v1/recipes/"+soup+"/comments", "Hello")
		say(eve, 404, "PUT", "/api/v1/comments/"+first.ID, "Hello")
		eve.want(404, "DELETE", "/api/v1/comments/"+first.ID, nil, nil)

		// The admin deletes the comment of another person.
		ben.want(204, "DELETE", "/api/v1/comments/"+second.ID, nil, nil)
		ben.want(404, "DELETE", "/api/v1/comments/"+second.ID, nil, nil)
		ann.want(204, "DELETE", "/api/v1/comments/"+first.ID, nil, nil)
		check(t, "after the deletes", texts(comments(joe, soup)), "Ben: Good. [edit false, delete false]")

		// A recipe with comments off keeps its comments and takes no new ones.
		settings := func(off bool) obj {
			return obj{"name": "Tomato soup", "settings": obj{
				"public": false, "showNutrition": false, "showAssets": false, "landscapeView": false, "locked": false,
				"disableComments": off,
			}}
		}
		ben.want(200, "PUT", "/api/v1/recipes/"+soup, settings(true), nil)
		say(ann, 409, "POST", "/api/v1/recipes/"+soup+"/comments", "One more.")
		check(t, "comments off", texts(comments(joe, soup)), "Ben: Good. [edit false, delete false]")
		ben.want(200, "PUT", "/api/v1/recipes/"+soup, settings(false), nil)
		say(ann, 201, "POST", "/api/v1/recipes/"+soup+"/comments", "One more.")
	})

	timeline := func(c *client, query string) []timelineEvent {
		t.Helper()
		var out struct{ Items []timelineEvent }
		c.want(200, "GET", "/api/v1/timeline?"+query, nil, &out)
		return out.Items
	}
	event := func(c *client, status int, method, path string, body obj) timelineEvent {
		t.Helper()
		var out timelineEvent
		c.want(status, method, path, body, &out)
		return out
	}
	lines := func(items []timelineEvent) string {
		out := make([]string, len(items))
		for i, ev := range items {
			who := "(deleted)"
			if ev.User != nil {
				who = ev.User.Name
			}
			out[i] = strings.TrimSpace(fmt.Sprintf("%s %s by %s of %s [%t] %s %s", ev.Kind, ev.Recipe.Name, who, ev.Household.Name, ev.CanEdit, ev.Meal, ev.Message))
		}
		return strings.Join(out, "\n")
	}
	now := time.Now()
	ago := func(days int) string { return now.AddDate(0, 0, -days).UTC().Format(time.RFC3339) }

	t.Run("the timeline", func(t *testing.T) {
		// At first the timeline has the new recipes, newest first.
		check(t, "new recipes", lines(timeline(ann, "")), strings.Join([]string{
			"created Joe's pie by joe of Neighbors [false]",
			"created Bean stew by Ben of Smiths [false]",
			"created Tomato soup by Ben of Smiths [false]",
		}, "\n"))
		check(t, "another group", lines(timeline(eve, "")), "created Eve's salad by Eve of Home [false]")

		old := event(ben, 201, "POST", "/api/v1/recipes/"+soup+"/timeline", obj{
			"kind": "made", "meal": "dinner", "message": "  With bread.  ", "happenedAt": ago(3),
		})
		if old.Kind != "made" || old.Meal != "dinner" || old.Message != "With bread." || old.Recipe.ID != soup ||
			old.User == nil || old.User.Name != "Ben" || old.Household.Name != "Smiths" || !old.CanEdit {
			t.Errorf("the entry is %+v", old)
		}
		m := marksOf(ben, soup)
		if m.TimesMade != 1 || m.LastMade == nil || !m.LastMade.Equal(old.HappenedAt) {
			t.Errorf("after the first time: %+v", m)
		}
		// Without a time, the entry is for now.
		latest := event(ann, 201, "POST", "/api/v1/recipes/"+soup+"/timeline", obj{"kind": "made"})
		if d := latest.HappenedAt.Sub(now); d < -time.Minute || d > time.Minute {
			t.Errorf("the time is %s", latest.HappenedAt)
		}
		// An older entry does not move "last made".
		event(ann, 201, "POST", "/api/v1/recipes/"+soup+"/timeline", obj{"kind": "made", "happenedAt": ago(10)})
		m = marksOf(ben, soup)
		if m.TimesMade != 3 || m.LastMade == nil || !m.LastMade.Equal(latest.HappenedAt) {
			t.Errorf("after three times: %+v", m)
		}
		// Each household has its own count.
		event(joe, 201, "POST", "/api/v1/recipes/"+soup+"/timeline", obj{"kind": "made", "happenedAt": ago(1)})
		if m := marksOf(joe, soup); m.TimesMade != 1 {
			t.Errorf("the other household: %+v", m)
		}
		if m := marksOf(ann, soup); m.TimesMade != 3 {
			t.Errorf("the first household: %+v", m)
		}
		note := event(joe, 201, "POST", "/api/v1/recipes/"+pie+"/timeline", obj{"kind": "note", "message": "The oven runs hot.", "happenedAt": ago(2)})
		event(ben, 201, "POST", "/api/v1/recipes/"+stew+"/timeline", obj{"kind": "made", "meal": "lunch", "happenedAt": ago(5)})

		for name, bad := range map[string]obj{
			"no kind":           {},
			"unknown kind":      {"kind": "eaten"},
			"created":           {"kind": "created"},
			"note without text": {"kind": "note", "message": "  "},
			"note with a meal":  {"kind": "note", "message": "x", "meal": "dinner"},
			"unknown meal":      {"kind": "made", "meal": "brunch"},
			"long text":         {"kind": "made", "message": strings.Repeat("x", 2001)},
			"future":            {"kind": "made", "happenedAt": now.AddDate(0, 0, 3).UTC().Format(time.RFC3339)},
			"long ago":          {"kind": "made", "happenedAt": "1700-01-01T00:00:00Z"},
			"not a time":        {"kind": "made", "happenedAt": "yesterday"},
		} {
			if got := ben.call("POST", "/api/v1/recipes/"+soup+"/timeline", bad, nil); got != 422 {
				t.Errorf("%s: status %d, want 422", name, got)
			}
		}
		event(eve, 404, "POST", "/api/v1/recipes/"+soup+"/timeline", obj{"kind": "made"})

		all := strings.Join([]string{
			"made Tomato soup by Ann of Smiths [true]",
			"created Joe's pie by joe of Neighbors [false]",
			"created Bean stew by Ben of Smiths [false]",
			"created Tomato soup by Ben of Smiths [false]",
			"made Tomato soup by joe of Neighbors [true]",
			"note Joe's pie by joe of Neighbors [true]  The oven runs hot.",
			"made Tomato soup by Ben of Smiths [true] dinner With bread.",
			"made Bean stew by Ben of Smiths [true] lunch",
			"made Tomato soup by Ann of Smiths [true]",
		}, "\n")
		// ben is an admin and can change all entries. ann can change the ones of her household.
		check(t, "all, as the admin", lines(timeline(ben, "")), all)
		check(t, "all, as ann", lines(timeline(ann, "")), strings.ReplaceAll(all, "of Neighbors [true]", "of Neighbors [false]"))
		check(t, "one recipe", lines(timeline(ann, "recipeId="+stew)), "created Bean stew by Ben of Smiths [false]\nmade Bean stew by Ben of Smiths [true] lunch")
		check(t, "one household", lines(timeline(ann, "householdId="+other.ID)), strings.Join([]string{
			"created Joe's pie by joe of Neighbors [false]",
			"made Tomato soup by joe of Neighbors [false]",
			"note Joe's pie by joe of Neighbors [false]  The oven runs hot.",
		}, "\n"))
		check(t, "kinds", lines(timeline(ann, "kinds=note,created&recipeId="+pie)),
			"created Joe's pie by joe of Neighbors [false]\nnote Joe's pie by joe of Neighbors [false]  The oven runs hot.")
		check(t, "made by one household", lines(timeline(joe, "kinds=made&householdId="+other.ID)), "made Tomato soup by joe of Neighbors [true]")
		ann.want(422, "GET", "/api/v1/timeline?kinds=eaten", nil, nil)
		ann.want(422, "GET", "/api/v1/timeline?recipeId=soup", nil, nil)
		ann.want(422, "GET", "/api/v1/timeline?cursor=abc", nil, nil)
		ann.want(404, "GET", "/api/v1/timeline?recipeId="+salad, nil, nil)

		// Pages of 2 give each entry one time, in the same order.
		var got []timelineEvent
		cursor := ""
		for i := 0; i < 10; i++ {
			var page struct {
				Items      []timelineEvent
				NextCursor string
			}
			ann.want(200, "GET", "/api/v1/timeline?limit=2&cursor="+cursor, nil, &page)
			got = append(got, page.Items...)
			if cursor = page.NextCursor; cursor == "" {
				break
			}
		}
		check(t, "pages", lines(got), strings.ReplaceAll(all, "of Neighbors [true]", "of Neighbors [false]"))

		// The list of recipes knows what the household made.
		check(t, "never made", names(ben, where("lastMade IS NULL")), "Joe's pie")
		check(t, "never made, the other household", names(joe, where("lastMade IS NULL")), "Bean stew, Joe's pie")
		check(t, "not in the last 4 days", names(ben, where("lastMade < $NOW-4d OR lastMade IS NULL")), "Bean stew, Joe's pie")
		check(t, "made 2 times or more", names(ben, where("timesMade >= 2")), "Tomato soup")
		check(t, "longest ago first", names(ben, sorted("lastMade", "asc")), "Joe's pie, Bean stew, Tomato soup")
		check(t, "latest first", names(ben, sorted("lastMade", "desc")), "Tomato soup, Bean stew, Joe's pie")
		check(t, "latest first, the other household", names(joe, sorted("lastMade", "desc"))[:11], "Tomato soup")

		// A rule of the planner can use it: only recipes that the household never made.
		var rule struct{ ID string }
		ben.want(201, "POST", "/api/v1/meal-plan/rules", obj{"filter": "lastMade IS NULL"}, &rule)
		for range 5 {
			var out struct{ Recipe *struct{ Name string } }
			ben.want(201, "POST", "/api/v1/meal-plan/entries/random", obj{"day": "2026-12-23", "entryType": "dinner"}, &out)
			if out.Recipe == nil || out.Recipe.Name != "Joe's pie" {
				t.Fatalf("random dinner: %+v", out.Recipe)
			}
		}
		ben.want(204, "DELETE", "/api/v1/meal-plan/rules/"+rule.ID, nil, nil)

		// A change: the people of the household and the admin.
		changed := event(ann, 200, "PUT", "/api/v1/timeline/"+old.ID, obj{"meal": "lunch", "message": "With rice."})
		if changed.Meal != "lunch" || changed.Message != "With rice." || !changed.HappenedAt.Equal(old.HappenedAt) || changed.Kind != "made" {
			t.Errorf("the changed entry is %+v", changed)
		}
		// A change replaces the meal and the text, and can move the time.
		changed = event(ben, 200, "PUT", "/api/v1/timeline/"+old.ID, obj{"happenedAt": ago(4)})
		if changed.Meal != "" || changed.Message != "" || changed.HappenedAt.Equal(old.HappenedAt) {
			t.Errorf("the entry with a new time is %+v", changed)
		}
		event(joe, 403, "PUT", "/api/v1/timeline/"+old.ID, obj{"message": "No."})
		joe.want(403, "DELETE", "/api/v1/timeline/"+old.ID, nil, nil)
		event(ben, 200, "PUT", "/api/v1/timeline/"+note.ID, obj{"message": "The oven runs very hot."})
		event(joe, 422, "PUT", "/api/v1/timeline/"+note.ID, obj{})
		event(joe, 422, "PUT", "/api/v1/timeline/"+note.ID, obj{"message": "x", "meal": "dinner"})
		event(ben, 422, "PUT", "/api/v1/timeline/"+old.ID, obj{"happenedAt": now.AddDate(0, 0, 3).UTC().Format(time.RFC3339)})
		// A 'created' entry has the id of its recipe, and is not a thing to change.
		event(ben, 404, "PUT", "/api/v1/timeline/"+soup, obj{"message": "x"})
		ben.want(404, "DELETE", "/api/v1/timeline/"+soup, nil, nil)
		event(eve, 404, "PUT", "/api/v1/timeline/"+old.ID, obj{"message": "x"})
		eve.want(404, "DELETE", "/api/v1/timeline/"+old.ID, nil, nil)

		// Without the latest entry, "last made" goes back to the one before.
		ann.want(204, "DELETE", "/api/v1/timeline/"+latest.ID, nil, nil)
		ann.want(404, "DELETE", "/api/v1/timeline/"+latest.ID, nil, nil)
		m = marksOf(ann, soup)
		if m.TimesMade != 2 || m.LastMade == nil || !m.LastMade.Equal(changed.HappenedAt) {
			t.Errorf("after the delete: %+v, want the time %s", m, changed.HappenedAt)
		}
	})

	count := func(table, where string, args ...any) int {
		t.Helper()
		var n int
		if err := e.pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table+" WHERE "+where, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	t.Run("a deleted account", func(t *testing.T) {
		mark(ann, 200, "PUT", "/api/v1/recipes/"+soup+"/rating", obj{"rating": 2})
		check(t, "before", marksOf(ben, soup).text(), "avg 3 of 2, mine 4, favorite false, made 2")
		if _, err := e.pool.Exec(context.Background(), "DELETE FROM users WHERE id = $1", annMe.ID); err != nil {
			t.Fatal(err)
		}
		// The rating and the favorites go. The comments and the timeline stay, without a name.
		check(t, "after", marksOf(ben, soup).text(), "avg 4 of 1, mine 4, favorite false, made 2")
		check(t, "comments", texts(comments(ben, soup)), "Ben: Good. [edit true, delete true]\n(deleted): One more. [edit false, delete true]")
		check(t, "timeline", lines(timeline(ben, "kinds=made&recipeId="+soup)), strings.Join([]string{
			"made Tomato soup by joe of Neighbors [true]",
			"made Tomato soup by Ben of Smiths [true]",
			"made Tomato soup by (deleted) of Smiths [true]",
		}, "\n"))
	})

	t.Run("a deleted recipe", func(t *testing.T) {
		for _, table := range []string{"recipe_marks", "recipe_comments", "recipe_events"} {
			if count(table, "recipe_id = $1", soup) == 0 {
				t.Fatalf("%s has nothing for the recipe before the delete", table)
			}
		}
		ben.want(204, "DELETE", "/api/v1/recipes/"+soup, nil, nil)
		for _, table := range []string{"recipe_marks", "recipe_comments", "recipe_events"} {
			if n := count(table, "recipe_id = $1", soup); n != 0 {
				t.Errorf("%s has %d rows of the deleted recipe", table, n)
			}
		}
		check(t, "timeline", lines(timeline(joe, "")), strings.Join([]string{
			"created Joe's pie by joe of Neighbors [false]",
			"created Bean stew by Ben of Smiths [false]",
			"note Joe's pie by joe of Neighbors [true]  The oven runs very hot.",
			"made Bean stew by Ben of Smiths [false] lunch",
		}, "\n"))
	})
}
