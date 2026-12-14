package server

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestMealPlanFeed(t *testing.T) {
	e := newEnv(t, true)
	admin, _ := e.setup(t, "ben")
	ann, _ := e.join(t, admin, "ann") // the same household, cannot manage it
	var other struct{ ID string }
	admin.want(201, "POST", "/api/v1/groups/self/households", obj{"name": "Neighbors"}, &other)
	joe := e.otherHousehold(t, admin, other.ID, "joe") // the same group, another household
	anon := newClient(t, e.url)

	type feed struct {
		Enabled   bool
		URL       string
		CreatedAt string
	}
	const feedPath = "/api/v1/meal-plan/feed"
	state := func(c *client) feed {
		t.Helper()
		var f feed
		c.want(200, "GET", feedPath, nil, &f)
		return f
	}
	// file asks for a calendar file as a calendar app does: without a sign-in.
	file := func(address, query, etag string) (int, http.Header, string) {
		t.Helper()
		path, ok := strings.CutPrefix(address, testBaseURL)
		if !ok {
			t.Fatalf("the address %q does not start with the address of the server", address)
		}
		req, _ := http.NewRequest("GET", e.url+path+query, nil)
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		return res.StatusCode, res.Header, string(body)
	}

	var soup struct{ ID, Slug string }
	admin.want(201, "POST", "/api/v1/recipes", obj{"name": "Tomato soup", "servings": 4}, &soup)
	today := time.Now().UTC()
	day := func(offset int) string { return today.AddDate(0, 0, offset).Format("2006-01-02") }
	stamp := func(offset int) string { return today.AddDate(0, 0, offset).Format("20060102") }
	entries := "/api/v1/meal-plan/entries"
	admin.want(201, "POST", entries, obj{"day": day(1), "entryType": "dinner", "recipeId": soup.ID, "recipeScale": 2, "note": "With bread; warm"}, nil)
	admin.want(201, "POST", entries, obj{"day": day(2), "entryType": "lunch", "title": "Leftovers"}, nil)
	admin.want(201, "POST", entries, obj{"day": day(-80), "entryType": "dinner", "title": "Some weeks ago"}, nil)
	admin.want(201, "POST", entries, obj{"day": day(-100), "entryType": "dinner", "title": "Too long ago"}, nil)
	// A week that started more than 90 days ago and ended less than 90 days ago.
	admin.want(201, "POST", entries, obj{"day": day(-95), "wholeWeek": true, "entryType": "snack", "title": "Old week"}, nil)
	joe.want(201, "POST", entries, obj{"day": day(1), "entryType": "dinner", "title": "Joe's dinner"}, nil)

	t.Run("the feed is off at first", func(t *testing.T) {
		anon.want(401, "GET", feedPath, nil, nil)
		anon.want(401, "PUT", feedPath, nil, nil)
		anon.want(401, "DELETE", feedPath, nil, nil)
		if f := state(admin); f.Enabled || f.URL != "" || f.CreatedAt != "" {
			t.Errorf("feed: %+v", f)
		}
		// Off is not an error.
		admin.want(204, "DELETE", feedPath, nil, nil)
	})

	t.Run("only a manager of the household turns it on and off", func(t *testing.T) {
		ann.want(403, "PUT", feedPath, nil, nil)
		ann.want(403, "DELETE", feedPath, nil, nil)
		var made feed
		admin.want(200, "PUT", feedPath, nil, &made)
		if !made.Enabled || made.CreatedAt == "" || !strings.HasPrefix(made.URL, testBaseURL+"/api/v1/meal-plan/feeds/") || !strings.HasSuffix(made.URL, "/meal-plan.ics") {
			t.Fatalf("new feed: %+v", made)
		}
		// Each person of the household reads the address. The other household has its own feed.
		if f := state(ann); f != made {
			t.Errorf("feed for ann: %+v, want %+v", f, made)
		}
		if f := state(joe); f.Enabled {
			t.Errorf("feed of the other household: %+v", f)
		}
	})

	address := state(admin).URL

	t.Run("the file", func(t *testing.T) {
		status, header, body := file(address, "", "")
		if status != 200 {
			t.Fatalf("status %d: %s", status, body)
		}
		if got := header.Get("Content-Type"); got != "text/calendar; charset=utf-8" {
			t.Errorf("content type %q", got)
		}
		if got := header.Get("Cache-Control"); got != "private, no-cache" {
			t.Errorf("cache control %q", got)
		}
		unfolded := strings.ReplaceAll(body, "\r\n ", "")
		for _, want := range []string{
			"BEGIN:VCALENDAR\r\nVERSION:2.0\r\n",
			"X-WR-CALNAME:Mealie - ",
			"DTSTART;VALUE=DATE:" + stamp(1) + "\r\nDTEND;VALUE=DATE:" + stamp(2) + "\r\nSUMMARY:Dinner: Tomato soup\r\n",
			`DESCRIPTION:With bread\; warm\n\n` + testBaseURL + "/recipe/" + soup.Slug + "\r\n",
			"URL:" + testBaseURL + "/recipe/" + soup.Slug + "\r\n",
			"SUMMARY:Lunch: Leftovers\r\n",
			"SUMMARY:Dinner: Some weeks ago\r\n",
			"DTSTART;VALUE=DATE:" + stamp(-95) + "\r\nDTEND;VALUE=DATE:" + stamp(-88) + "\r\nSUMMARY:Snack: Old week\r\n",
			"END:VCALENDAR\r\n",
		} {
			if !strings.Contains(unfolded, want) {
				t.Errorf("no %q in:\n%s", want, unfolded)
			}
		}
		for _, not := range []string{"Too long ago", "Joe's dinner"} {
			if strings.Contains(unfolded, not) {
				t.Errorf("%q is in the file", not)
			}
		}
		for _, line := range strings.Split(strings.TrimSuffix(body, "\r\n"), "\r\n") {
			if len(line) > 75 || strings.ContainsAny(line, "\r\n") {
				t.Errorf("a line that is too long or has a bare line break: %q", line)
			}
		}

		// The app has the file: 304 without a body, until the plan changes.
		etag := header.Get("ETag")
		if etag == "" {
			t.Fatal("no ETag")
		}
		if status, _, body := file(address, "", etag); status != 304 || body != "" {
			t.Errorf("with the ETag: status %d, body %q", status, body)
		}
		admin.want(201, "POST", entries, obj{"day": day(3), "entryType": "dessert", "title": "Ice cream"}, nil)
		if status, header, body := file(address, "", etag); status != 200 || !strings.Contains(body, "Ice cream") || header.Get("ETag") == etag {
			t.Errorf("after a change: status %d", status)
		}
	})

	t.Run("options of the address", func(t *testing.T) {
		q := url.Values{
			"types": {"dinner,dessert"}, "recipesOnly": {"true"}, "tz": {"America/New_York"}, "dinner": {"18:30"}, "length": {"90"},
			"summary": {"${title} x${batches} (${servings} servings)"}, "description": {"${slug}"},
		}
		status, _, body := file(address, "?"+q.Encode(), "")
		if status != 200 {
			t.Fatalf("status %d: %s", status, body)
		}
		if n := strings.Count(body, "BEGIN:VEVENT"); n != 1 {
			t.Errorf("%d events, want 1:\n%s", n, body)
		}
		ny, err := time.LoadLocation("America/New_York")
		if err != nil {
			t.Fatal(err)
		}
		y, m, d := today.AddDate(0, 0, 1).Date()
		start := time.Date(y, m, d, 18, 30, 0, 0, ny).UTC()
		for _, want := range []string{
			"X-WR-TIMEZONE:America/New_York\r\n",
			"DTSTART:" + start.Format("20060102T150405Z") + "\r\nDTEND:" + start.Add(90*time.Minute).Format("20060102T150405Z") + "\r\n",
			"SUMMARY:Tomato soup x2 (8 servings)\r\n",
			"DESCRIPTION:" + soup.Slug + "\r\n",
		} {
			if !strings.Contains(body, want) {
				t.Errorf("no %q in:\n%s", want, body)
			}
		}

		for name, query := range map[string]string{
			"a type that does not exist": "?types=supper",
			"a zone that does not exist": "?tz=Mars/Olympus",
			"the zone of the server":     "?tz=Local",
			"a path as the zone":         "?tz=../../etc/passwd",
			"a time without a zero":      "?dinner=8:00",
			"a time after the day":       "?lunch=24:00",
			"a length of 0":              "?length=0",
			"a length above a day":       "?length=1441",
			"a summary that is too long": "?summary=" + strings.Repeat("a", 501),
		} {
			if status, _, body := file(address, query, ""); status != 422 {
				t.Errorf("%s: status %d, want 422: %s", name, status, body)
			}
		}
	})

	t.Run("a new address stops the old one", func(t *testing.T) {
		var made feed
		admin.want(200, "PUT", feedPath, nil, &made)
		if made.URL == address {
			t.Fatal("the address did not change")
		}
		if status, _, _ := file(address, "", ""); status != 404 {
			t.Errorf("the old address: status %d, want 404", status)
		}
		if status, _, _ := file(made.URL, "", ""); status != 200 {
			t.Errorf("the new address: status %d, want 200", status)
		}
		// A token that no feed has, and a token that is too short.
		if status, _, _ := file(testBaseURL+"/api/v1/meal-plan/feeds/"+strings.Repeat("a", 43)+"/meal-plan.ics", "", ""); status != 404 {
			t.Errorf("a token that no feed has: status %d, want 404", status)
		}
		if status, _, _ := file(testBaseURL+"/api/v1/meal-plan/feeds/short/meal-plan.ics", "", ""); status != 422 {
			t.Errorf("a short token: status %d, want 422", status)
		}

		admin.want(204, "DELETE", feedPath, nil, nil)
		if status, _, _ := file(made.URL, "", ""); status != 404 {
			t.Errorf("after the feed is off: status %d, want 404", status)
		}
		if f := state(admin); f.Enabled || f.URL != "" {
			t.Errorf("feed after it is off: %+v", f)
		}
	})

	t.Run("a deleted household takes its feed with it", func(t *testing.T) {
		var made feed
		admin.want(200, "PUT", feedPath, nil, &made)
		ctx := context.Background()
		// A household with people cannot be deleted through the API, so the test does it in the database.
		var n int
		if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM meal_plan_feeds`).Scan(&n); err != nil || n != 1 {
			t.Fatalf("feeds: %d, %v", n, err)
		}
		if _, err := e.pool.Exec(ctx, `DELETE FROM groups`); err != nil {
			t.Fatal(err)
		}
		if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM meal_plan_feeds`).Scan(&n); err != nil || n != 0 {
			t.Errorf("feeds after the group is gone: %d, %v", n, err)
		}
		if status, _, _ := file(made.URL, "", ""); status != 404 {
			t.Errorf("the feed of a deleted household: status %d, want 404", status)
		}
	})
}

// The token of a feed is a secret, so the request log does not have it.
func TestLogPath(t *testing.T) {
	for path, want := range map[string]string{
		"/api/v1/meal-plan/feed":                        "/api/v1/meal-plan/feed",
		"/api/v1/meal-plan/feeds/s3cret/meal-plan.ics":  "/api/v1/meal-plan/feeds/(token)/meal-plan.ics",
		"/api/v1/meal-plan/feeds/s3cret":                "/api/v1/meal-plan/feeds/(token)/",
		"/api/v1/meal-plan/feeds/s3cret/other/and/more": "/api/v1/meal-plan/feeds/(token)/other/and/more",
		"/api/v1/recipes":                               "/api/v1/recipes",
	} {
		if got := logPath(path); got != want {
			t.Errorf("logPath(%q) = %q, want %q", path, got, want)
		}
	}

	var out bytes.Buffer
	log := slog.New(slog.NewTextHandler(&out, nil))
	h := requestLogger(log, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/v1/meal-plan/feeds/s3cret-token/meal-plan.ics?dinner=18:00", nil))
	if strings.Contains(out.String(), "s3cret") || !strings.Contains(out.String(), "(token)/meal-plan.ics") {
		t.Errorf("the log: %s", out.String())
	}
}
