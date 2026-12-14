package server

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/goatcheese82/mealie/server/internal/social"
)

// TestPlannedMeals checks the timeline entries that the server writes for
// the recipes of the meal plans when a day is over.
func TestPlannedMeals(t *testing.T) {
	e := newEnv(t, true)
	ben, benMe := e.setup(t, "ben")
	ann, _ := e.join(t, ben, "ann")
	var other struct{ ID string }
	ben.want(201, "POST", "/api/v1/groups/self/households", obj{"name": "Neighbors"}, &other)
	joe := e.otherHousehold(t, ben, other.ID, "joe")

	create := func(c *client, name string) string {
		t.Helper()
		var out struct{ ID string }
		c.want(201, "POST", "/api/v1/recipes", obj{"name": name}, &out)
		return out.ID
	}
	soup, stew := create(ben, "Tomato soup"), create(ben, "Bean stew")
	plan := func(c *client, body obj) {
		t.Helper()
		c.want(201, "POST", "/api/v1/meal-plan/entries", body, nil)
	}
	// made gives the "made" entries of the timeline, the oldest first, as
	// "day hour recipe meal by person of household".
	york, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	made := func(zone *time.Location) []string {
		t.Helper()
		var out struct{ Items []timelineEvent }
		ben.want(200, "GET", "/api/v1/timeline?kinds=made&limit=100", nil, &out)
		lines := []string{}
		for _, ev := range out.Items {
			who := "nobody"
			if ev.User != nil {
				who = ev.User.Name
			}
			what := ev.Recipe.Name
			if ev.Meal != "" {
				what += " " + ev.Meal
			}
			lines = append(lines, fmt.Sprintf("%s %s by %s of %s",
				ev.HappenedAt.In(zone).Format("Jan 02 15:04"), what, who, ev.Household.Name))
		}
		sort.Strings(lines)
		return lines
	}
	same := func(what string, got []string, want ...string) {
		t.Helper()
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("%s:\n got %q\nwant %q", what, got, want)
		}
	}
	svc := social.New(e.pool)
	run := func(now time.Time, zone *time.Location) int {
		t.Helper()
		n, err := svc.LogPlannedMeals(context.Background(), now, zone)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}

	// It is 11 PM on June 9 in New York, and 3 AM on June 10 in UTC.
	now := time.Date(2026, 6, 10, 3, 0, 0, 0, time.UTC)
	// The soup is on the plan two times for June 8: one entry on the
	// timeline, for the first of the two in the list of the day.
	plan(ben, obj{"day": "2026-06-08", "entryType": "dinner", "recipeId": soup})
	plan(ann, obj{"day": "2026-06-08", "entryType": "lunch", "recipeId": soup})
	// An entry without a recipe.
	plan(ben, obj{"day": "2026-06-08", "entryType": "breakfast", "title": "Toast"})
	// Ann said on that evening that she made the stew.
	plan(ben, obj{"day": "2026-06-07", "entryType": "dinner", "recipeId": stew})
	ann.want(201, "POST", "/api/v1/recipes/"+stew+"/timeline", obj{"kind": "made", "happenedAt": "2026-06-07T20:00:00-04:00"}, nil)
	// A day that is not over in New York.
	plan(ben, obj{"day": "2026-06-09", "entryType": "dinner", "recipeId": stew})
	// The oldest day that the server looks at, and the day before it.
	plan(ben, obj{"day": "2026-06-02", "entryType": "lunch", "recipeId": stew})
	plan(ben, obj{"day": "2026-06-01", "entryType": "dinner", "recipeId": soup})
	// An entry for a week has no day.
	plan(ben, obj{"day": "2026-06-07", "wholeWeek": true, "entryType": "dinner", "recipeId": soup})
	// Another household has its own plan and its own timeline entries.
	plan(joe, obj{"day": "2026-06-08", "entryType": "dessert", "recipeId": soup})

	if n := run(now, york); n != 3 {
		t.Errorf("first run: %d entries, want 3", n)
	}
	want := []string{
		"Jun 02 12:00 Bean stew lunch by Ben of Smiths",
		"Jun 07 20:00 Bean stew by Ann of Smiths",
		"Jun 08 12:00 Tomato soup lunch by Ann of Smiths",
		"Jun 08 19:00 Tomato soup dessert by joe of Neighbors",
	}
	same("after the first run", made(york), want...)

	// A second run finds nothing new.
	if n := run(now, york); n != 0 {
		t.Errorf("second run: %d entries, want 0", n)
	}
	same("after the second run", made(york), want...)

	// A person deletes an entry, and it does not come back.
	var all struct{ Items []timelineEvent }
	ben.want(200, "GET", "/api/v1/timeline?kinds=made&recipeId="+soup+"&householdId="+benMe.Household.ID, nil, &all)
	if len(all.Items) != 1 {
		t.Fatalf("made entries of the soup: %+v", all.Items)
	}
	ann.want(204, "DELETE", "/api/v1/timeline/"+all.Items[0].ID, nil, nil)
	if n := run(now.Add(30*time.Minute), york); n != 0 {
		t.Errorf("after the delete: %d entries, want 0", n)
	}
	want = append(want[:2], want[3])
	same("after the delete", made(york), want...)

	// Two hours later June 9 is over in New York.
	if n := run(now.Add(2*time.Hour), york); n != 1 {
		t.Errorf("after midnight: %d entries, want 1", n)
	}
	same("after midnight", made(york),
		"Jun 02 12:00 Bean stew lunch by Ben of Smiths",
		"Jun 07 20:00 Bean stew by Ann of Smiths",
		"Jun 08 19:00 Tomato soup dessert by joe of Neighbors",
		"Jun 09 18:00 Bean stew dinner by Ben of Smiths")

	// The entries that the server looked at have a mark. The entry of
	// June 1, which was too old, and the entry for a week have none.
	var marked, open int
	if err := e.pool.QueryRow(context.Background(),
		`SELECT count(*) FILTER (WHERE made_logged_at IS NOT NULL), count(*) FILTER (WHERE made_logged_at IS NULL) FROM meal_plan_entries`,
	).Scan(&marked, &open); err != nil {
		t.Fatal(err)
	}
	if marked != 7 || open != 2 {
		t.Errorf("%d entries with a mark and %d without, want 7 and 2", marked, open)
	}

	// Without a zone a day ends at midnight UTC.
	plan(ben, obj{"day": "2026-06-10", "entryType": "snack", "recipeId": soup})
	if n := run(time.Date(2026, 6, 10, 23, 59, 0, 0, time.UTC), nil); n != 0 {
		t.Errorf("before midnight UTC: %d entries, want 0", n)
	}
	if n := run(time.Date(2026, 6, 11, 0, 1, 0, 0, time.UTC), nil); n != 1 {
		t.Errorf("after midnight UTC: %d entries, want 1", n)
	}
	same("after midnight UTC", made(time.UTC),
		"Jun 02 16:00 Bean stew lunch by Ben of Smiths",
		"Jun 08 00:00 Bean stew by Ann of Smiths",
		"Jun 08 23:00 Tomato soup dessert by joe of Neighbors",
		"Jun 09 22:00 Bean stew dinner by Ben of Smiths",
		"Jun 10 15:00 Tomato soup snack by Ben of Smiths")
}
