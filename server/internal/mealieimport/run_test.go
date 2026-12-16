package mealieimport

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/goatcheese82/mealie/server/internal/database"
	"github.com/goatcheese82/mealie/server/internal/media"
	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/testdb"
)

// fixture is a backup that Mealie 3.33 made. See testdata/README.md.
const fixture = "testdata/mealie-3.33-backup.zip"

// writeZip makes a zip file with the given files and returns its path.
func writeZip(t *testing.T, files map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "backup.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for name, content := range files {
		part, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(part, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestOpen(t *testing.T) {
	if _, err := Open(filepath.Join(t.TempDir(), "none.zip")); err == nil {
		t.Error("a file that is not there: no error")
	}
	if _, err := Open(writeZip(t, map[string]string{"data/x.txt": "x"})); !errors.Is(err, ErrNotBackup) {
		t.Errorf("a zip without database.json: %v", err)
	}
	if _, err := Open(writeZip(t, map[string]string{"database.json": `{"groups": 5}`})); err == nil {
		t.Error("a table that is not a list: no error")
	}
	if _, err := Open(writeZip(t, map[string]string{"database.json": `{"groups": [{"id": "x"}]}`})); err == nil {
		t.Error("an id that is not an id: no error")
	}

	b, err := Open(fixture)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if b.Version() != SupportedVersion {
		t.Errorf("version: %q", b.Version())
	}
	d := b.dump
	if len(d.Groups) != 1 || len(d.Households) != 2 || len(d.Users) != 2 || len(d.Recipes) != 4 || len(d.Ingredients) != 10 ||
		len(d.Foods) < 500 || len(d.Assets) != 2 {
		t.Errorf("rows: %d groups, %d households, %d users, %d recipes, %d ingredient lines, %d foods, %d assets",
			len(d.Groups), len(d.Households), len(d.Users), len(d.Recipes), len(d.Ingredients), len(d.Foods), len(d.Assets))
	}
	if len(d.Comments) != 1 || len(d.Marks) != 2 || len(d.TimelineEvents) != 7 || len(d.Cookbooks) != 4 || len(d.MealPlans) != 5 ||
		len(d.ShoppingListItems) != 8 || len(d.ShoppingListLabels) != 40 {
		t.Errorf("rows: %d comments, %d marks, %d events, %d cookbooks, %d meal plan entries, %d items, %d places of labels",
			len(d.Comments), len(d.Marks), len(d.TimelineEvents), len(d.Cookbooks), len(d.MealPlans), len(d.ShoppingListItems),
			len(d.ShoppingListLabels))
	}
	if len(d.GroupPreferences) != 1 || !d.GroupPreferences[0].Private.Or(false) || len(d.ShareTokens) != 0 {
		t.Errorf("rows: group preferences %+v, %d share links", d.GroupPreferences, len(d.ShareTokens))
	}
	// A table that the import does not read is counted.
	if d.Other["ai_provider_settings"] != 1 {
		t.Errorf("other tables: %v", d.Other)
	}
	var soup recipeRow
	for _, r := range d.Recipes {
		if r.Slug == "tomato-soup" {
			soup = r
		}
	}
	if !b.hasImage(soup.ID.UUID) || !b.hasAsset(soup.ID.UUID, "recipe-card.pdf") || !b.hasAsset(soup.ID.UUID, "step-photo.png") ||
		b.hasAsset(soup.ID.UUID, "original.webp") {
		t.Errorf("files of the soup: images %v, assets %v", b.images, b.assets)
	}
	// Only the original image is read. Mealie's smaller copies are not.
	if name := b.images[soup.ID.UUID].Name; filepath.Base(name) != "original.webp" {
		t.Errorf("image: %s", name)
	}
}

func TestRun(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := database.Migrate(ctx, pool, log); err != nil {
		t.Fatal(err)
	}
	count := func(table string) int {
		t.Helper()
		var n int
		// The table names are constants of this test.
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	imported := func(r *Report, name string) int {
		t.Helper()
		for _, c := range r.Imported {
			if c.Name == name {
				return c.N
			}
		}
		t.Fatalf("the report has no %q: %+v", name, r.Imported)
		return 0
	}
	backup, err := Open(fixture)
	if err != nil {
		t.Fatal(err)
	}
	defer backup.Close()
	dataDir := t.TempDir()
	files := media.New(dataDir)
	if !files.CanConvertImages() && os.Getenv("MEALIE_REQUIRE_VIPS") != "" {
		t.Fatal("vipsthumbnail is not installed")
	}

	t.Run("another version", func(t *testing.T) {
		old, err := Open(writeZip(t, map[string]string{"database.json": `{"alembic_version": [{"version_num": "0123456789ab"}], "groups": []}`}))
		if err != nil {
			t.Fatal(err)
		}
		defer old.Close()
		var versionErr *VersionError
		if _, err := Run(ctx, pool, files, old, Options{}); !errors.As(err, &versionErr) || versionErr.Got != "0123456789ab" {
			t.Errorf("error: %v", err)
		}
		report, err := Run(ctx, pool, files, old, Options{AnyVersion: true})
		if err != nil || imported(report, "groups") != 0 {
			t.Errorf("with AnyVersion: %+v, %v", report, err)
		}
	})

	t.Run("no image tools", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		if _, err := Run(ctx, pool, media.New(t.TempDir()), backup, Options{}); !errors.Is(err, ErrNoImageTools) {
			t.Errorf("error: %v", err)
		}
		if count("groups") != 0 {
			t.Error("the database has rows")
		}
	})

	t.Run("dry run", func(t *testing.T) {
		report, err := Run(ctx, pool, files, backup, Options{DryRun: true, NoImages: !files.CanConvertImages()})
		if err != nil {
			t.Fatal(err)
		}
		if !report.DryRun || imported(report, "recipes") != 4 || imported(report, "attached files") != 2 {
			t.Errorf("report: %+v", report)
		}
		if count("groups") != 0 || count("recipes") != 0 || count("foods") != 0 {
			t.Error("the dry run left rows")
		}
		if entries, _ := os.ReadDir(dataDir); len(entries) != 0 {
			t.Errorf("the dry run left files: %v", entries)
		}
	})

	var report *Report
	t.Run("import", func(t *testing.T) {
		var lines []string
		var err error
		report, err = Run(ctx, pool, files, backup, Options{
			NoImages: !files.CanConvertImages(), Progress: func(line string) { lines = append(lines, line) },
		})
		if err != nil {
			t.Fatal(err)
		}
		for name, want := range map[string]int{
			"groups": 1, "households": 2, "users": 2, "labels": 20, "tags": 3, "categories": 2, "tools": 2, "units": 31,
			"food substitutions": 4, "recipes": 4, "ingredient lines": 10, "steps": 4, "notes": 2, "attached files": 2,
			"ratings and favorites": 2, "comments": 1, "timeline entries": 4, "cookbooks": 4, "meal plan entries": 5,
			"meal plan rules": 2, "shopping lists": 2, "shopping list items": 8,
		} {
			if got := imported(report, name); got != want {
				t.Errorf("%s: %d, want %d", name, got, want)
			}
		}
		for table, want := range map[string]int{
			"groups": 1, "households": 2, "users": 2, "labels": 20, "units": 31, "food_substitutions": 2,
			"recipe_ingredient_substitutions": 2, "recipes": 4, "recipe_ingredients": 10, "recipe_instructions": 4,
			"recipe_instruction_ingredients": 4, "recipe_notes": 2, "recipe_tags": 3, "recipe_categories": 2,
			"recipe_tools": 2, "recipe_assets": 2, "household_foods": 1,
			"recipe_marks": 2, "recipe_comments": 1, "recipe_events": 4, "cookbooks": 4, "meal_plan_entries": 5,
			"meal_plan_rules": 2, "shopping_lists": 2, "shopping_list_items": 8, "shopping_list_item_recipes": 5,
			"shopping_list_labels": 40,
		} {
			if got := count(table); got != want {
				t.Errorf("table %s: %d rows, want %d", table, got, want)
			}
		}
		if got := count("foods"); got != imported(report, "foods") || got < 500 {
			t.Errorf("foods: %d", got)
		}
		if len(report.NotImported) != 0 || len(lines) == 0 {
			t.Errorf("not imported: %+v, progress: %v", report.NotImported, lines)
		}
		// The username with a space, the cookbook with a filter that has no
		// match here, the rule without a filter, and the last-made date
		// without an event.
		if len(report.Warnings) != 4 && files.CanConvertImages() {
			t.Errorf("warnings: %q", report.Warnings)
		}

		// The times of Mealie stay, also on the recipe with an image.
		var soup recipeRow
		for _, r := range backup.dump.Recipes {
			if r.Slug == "tomato-soup" {
				soup = r
			}
		}
		id := soup.ID.UUID.String()
		var created, updated time.Time
		var version string
		if err := pool.QueryRow(ctx, `SELECT created_at, updated_at, coalesce(image_version, '') FROM recipes WHERE id = $1`,
			soup.ID.UUID).Scan(&created, &updated, &version); err != nil {
			t.Fatal(err)
		}
		if !created.Equal(soup.CreatedAt.Time) || !updated.Equal(soup.DateUpdated.Time) || soup.DateUpdated.IsZero() {
			t.Errorf("times of the soup: %v %v, Mealie has %v %v", created, updated, soup.CreatedAt, soup.DateUpdated)
		}
		assets, _ := os.ReadDir(filepath.Join(dataDir, "recipes", id, "assets"))
		if len(assets) != 2 {
			t.Errorf("asset files: %v", assets)
		}
		if files.CanConvertImages() {
			if imported(report, "recipe images") != 1 || version == "" {
				t.Errorf("image: %d in the report, version %q", imported(report, "recipe images"), version)
			}
			for _, size := range media.Sizes {
				if _, err := os.Stat(files.ImagePath(uuid.MustParse(id), size)); err != nil {
					t.Errorf("image file: %v", err)
				}
			}
		} else if imported(report, "recipe images") != 0 || version != "" {
			t.Errorf("no tools, and an image: %q", version)
		}
	})

	// rows gives the answer of a query as one text for each row, with the
	// columns joined by " | ".
	rows := func(query string, args ...any) []string {
		t.Helper()
		answer, err := pool.Query(ctx, query, args...)
		if err != nil {
			t.Fatal(err)
		}
		defer answer.Close()
		out := []string{}
		for answer.Next() {
			values, err := answer.Values()
			if err != nil {
				t.Fatal(err)
			}
			parts := make([]string, len(values))
			for i, v := range values {
				switch v := v.(type) {
				case nil:
					parts[i] = "-"
				case time.Time:
					parts[i] = v.UTC().Format("2006-01-02 15:04")
				default:
					parts[i] = fmt.Sprint(v)
				}
			}
			out = append(out, strings.Join(parts, " | "))
		}
		if err := answer.Err(); err != nil {
			t.Fatal(err)
		}
		return out
	}
	same := func(what string, got []string, want ...string) {
		t.Helper()
		if !slices.Equal(got, want) {
			t.Errorf("%s:\n got %q\nwant %q", what, got, want)
		}
	}
	id := func(table, name string) string {
		t.Helper()
		got := rows("SELECT id::text FROM "+table+" WHERE name = $1", name)
		if len(got) != 1 {
			t.Fatalf("%s %q: %d rows", table, name, len(got))
		}
		return got[0]
	}

	t.Run("marks, comments and the timeline", func(t *testing.T) {
		same("marks", rows(`SELECT r.slug, m.rating, m.favorite, u.email FROM recipe_marks m
			JOIN recipes r ON r.id = m.recipe_id JOIN users u ON u.id = m.user_id ORDER BY r.slug`),
			"soda-bread | 3 | false | changeme@example.com", "tomato-soup | 4.5 | true | changeme@example.com")
		// Nobody changed the comment, so its two times are the same.
		same("comments", rows(`SELECT r.slug, c.body, u.email, c.updated_at = c.created_at FROM recipe_comments c
			JOIN recipes r ON r.id = c.recipe_id JOIN users u ON u.id = c.user_id`),
			"tomato-soup | Lovely. | changeme@example.com | true")
		// The event of "I made this" loses its subject, which is the name
		// of the person. The event of the meal plan gets its meal. A
		// subject that says something else stays, in front of the message.
		// The bread has an entry for its last-made date.
		same("timeline", rows(`SELECT r.slug, e.kind, e.meal, e.message, e.happened_at, u.email, h.slug FROM recipe_events e
			JOIN recipes r ON r.id = e.recipe_id JOIN households h ON h.id = e.household_id
			LEFT JOIN users u ON u.id = e.user_id ORDER BY e.happened_at`),
			"tomato-soup | made | - | A new pot\nIt holds twice as much. | 2026-02-10 12:00 | changeme@example.com | family",
			"soda-bread | made | - |  | 2026-02-14 09:00 | - | family",
			"tomato-soup | made | dinner |  | 2026-02-20 12:00 | changeme@example.com | family",
			"tomato-soup | made | - | With extra basil. | 2026-03-01 18:30 | changeme@example.com | family")
	})

	t.Run("cookbooks", func(t *testing.T) {
		quick, dinner := id("tags", "Quick"), id("categories", "Dinner")
		same("cookbooks", rows(`SELECT h.slug, c.position, c.slug, c.name, c.description, c.filter FROM cookbooks c
			JOIN households h ON h.id = c.household_id ORDER BY h.slug, c.position`),
			"family | 0 | quick-dinners | Quick dinners | Quick dinners, from the test data. | tags.id IN ["+quick+"] AND categories.id CONTAINS ALL ["+dinner+"]",
			"family | 1 | not-made-lately | Not made lately | Not made lately, from the test data. | lastMade <= $NOW-30d OR lastMade IS NULL",
			"family | 2 | our-group | Our group | Our group, from the test data. | ",
			"neighbours | 0 | quick-dinners-1 | Quick dinners |  | ")
		// Each filter is one that the server accepts.
		for _, f := range rows(`SELECT filter FROM cookbooks UNION ALL SELECT filter FROM meal_plan_rules`) {
			if err := recipes.CheckFilter(f); err != nil {
				t.Errorf("filter %q: %v", f, err)
			}
		}
		var found bool
		for _, w := range report.Warnings {
			found = found || (strings.Contains(w, `Cookbook "Our group"`) && strings.Contains(w, `group_id = "`))
		}
		if !found {
			t.Errorf("no warning for the cookbook: %q", report.Warnings)
		}
	})

	t.Run("the meal plan", func(t *testing.T) {
		// The days of the backup are over, so the server does not write
		// timeline entries for them again.
		same("looked at for the timeline", rows(`SELECT end_day IS NULL, made_logged_at IS NOT NULL, count(*)
			FROM meal_plan_entries GROUP BY 1, 2 ORDER BY 1`), "false | false | 1", "true | true | 4")
		same("entries", rows(`SELECT h.slug, e.day::text, e.end_day::text, e.entry_type, e.position, e.title, e.note,
				r.slug, e.recipe_scale, u.email FROM meal_plan_entries e
			JOIN households h ON h.id = e.household_id JOIN users u ON u.id = e.user_id
			LEFT JOIN recipes r ON r.id = e.recipe_id ORDER BY h.slug, e.end_day NULLS FIRST, e.day, e.position`),
			"family | 2026-03-02 | - | dinner | 0 |  |  | tomato-soup | 2 | changeme@example.com",
			"family | 2026-03-02 | - | dinner | 1 | Leftovers | From Sunday. | - | 1 | changeme@example.com",
			"family | 2026-03-03 | - | breakfast | 0 |  |  | soda-bread | 1 | changeme@example.com",
			"family | 2026-03-02 | 2026-03-08 | snack | 0 | Fruit |  | - | 1 | changeme@example.com",
			"neighbours | 2026-03-02 | - | lunch | 0 | Soup next door |  | - | 1 | anna@example.com")
		same("rules", rows(`SELECT h.slug, r.weekday, r.entry_type, r.filter FROM meal_plan_rules r
			JOIN households h ON h.id = r.household_id ORDER BY r.weekday NULLS LAST`),
			"family | monday | dinner | tags.id IN ["+id("tags", "Quick")+"]",
			"family | - | - | lastMade <= $NOW-14d OR lastMade IS NULL")
	})

	t.Run("shopping lists", func(t *testing.T) {
		same("lists", rows(`SELECT h.slug, l.name, u.email FROM shopping_lists l
			JOIN households h ON h.id = l.household_id JOIN users u ON u.id = l.user_id ORDER BY l.name`),
			"neighbours | Market | anna@example.com", "family | Weekly shop | changeme@example.com")
		// The five items of the soup come first, in the order of Mealie,
		// then the three items that a person added. The item of the stock,
		// which is an ingredient of the soup, names the soup: two batches
		// of the soup, with one onion for a batch.
		same("items", rows(`SELECT i.position, coalesce(f.name, ''), i.note, i.quantity, coalesce(un.name, ''), i.checked,
				coalesce(lb.name, ''), coalesce(r.slug, ''), coalesce(p.quantity, 0), coalesce(p.scale, 0)
			FROM shopping_list_items i
			LEFT JOIN foods f ON f.id = i.food_id LEFT JOIN units un ON un.id = i.unit_id
			LEFT JOIN labels lb ON lb.id = i.label_id
			LEFT JOIN shopping_list_item_recipes p ON p.item_id = i.id LEFT JOIN recipes r ON r.id = p.recipe_id
			ORDER BY i.position`),
			"0 | tomato | chopped | 3 | cup | false |  | tomato-soup | 1.5 | 2",
			"1 | salt | to taste | 0 |  | false |  | tomato-soup | 0 | 2",
			"2 |  | crusty bread | 0 |  | false |  | tomato-soup | 0 | 2",
			"3 | onion |  | 2 |  | false |  | tomato-soup | 1 | 2",
			"4 |  | water to cover | 0 |  | false |  | tomato-soup | 0 | 2",
			"5 |  | paper towels | 0 |  | false |  |  | 0 | 0",
			"6 | butter | unsalted | 2 | cup | true |  |  | 0 | 0",
			"7 | tomato |  | 4 |  | false | Beverages |  | 0 | 0")
		// Each list has a place for each label, and the places of a list
		// are 0 to 19.
		same("labels", rows(`SELECT count(*), count(DISTINCT label_id), min(position), max(position)
			FROM shopping_list_labels GROUP BY list_id`), "20 | 20 | 0 | 19", "20 | 20 | 0 | 19")
	})

	// The backup of the test data has a private group and no share link.
	// This backup is written by hand, with the rows as Mealie writes them,
	// and goes into a database of its own.
	t.Run("share links and a group that is not private", func(t *testing.T) {
		if _, err := pool.Exec(ctx, "CREATE DATABASE links"); err != nil {
			t.Fatal(err)
		}
		config := pool.Config().Copy()
		config.ConnConfig.Database = "links"
		links, err := pgxpool.NewWithConfig(ctx, config)
		if err != nil {
			t.Fatal(err)
		}
		defer links.Close()
		if err := database.Migrate(ctx, links, log); err != nil {
			t.Fatal(err)
		}
		const (
			open, closed = "11111111111141118111111111111111", "22222222222242228222222222222222"
			house, shut  = "33333333333343338333333333333333", "44444444444444448444444444444444"
			hidden, user = "55555555555545558555555555555555", "66666666666646668666666666666666"
			soup, link   = "77777777777747778777777777777777", "88888888888848888888888888888888"
			ended        = "99999999999949998999999999999999"
		)
		end := time.Now().UTC().AddDate(0, 0, 12).Truncate(time.Second)
		data := fmt.Sprintf(`{
			"alembic_version": [{"version_num": %q}],
			"groups": [{"id": %q, "name": "Open", "slug": "open"}, {"id": %q, "name": "Closed", "slug": "closed"}],
			"group_preferences": [{"group_id": %q, "private_group": false}, {"group_id": %q, "private_group": true}],
			"households": [
				{"id": %q, "group_id": %q, "name": "House", "slug": "house"},
				{"id": %q, "group_id": %q, "name": "Shut", "slug": "shut"},
				{"id": %q, "group_id": %q, "name": "Hidden", "slug": "hidden"}],
			"household_preferences": [
				{"household_id": %q, "private_household": false},
				{"household_id": %q, "private_household": true},
				{"household_id": %q, "private_household": false}],
			"users": [{"id": %q, "group_id": %q, "household_id": %q, "email": "ben@example.com", "username": "ben",
				"full_name": "Ben", "password": "x", "admin": true}],
			"recipes": [{"id": %q, "group_id": %q, "household_id": %q, "user_id": %q, "name": "Soup", "slug": "soup"}],
			"recipe_share_tokens": [
				{"id": %q, "group_id": %q, "recipe_id": %q, "created_at": "2026-12-01T10:00:00.123456", "expires_at": %q},
				{"id": %q, "group_id": %q, "recipe_id": %q, "created_at": "2026-01-01T10:00:00", "expires_at": "2026-01-31T10:00:00"}]
		}`, SupportedVersion, open, closed, open, closed, house, open, shut, open, hidden, closed, house, shut, hidden,
			user, open, house, soup, open, house, user,
			link, open, soup, end.Format("2006-01-02T15:04:05.000000"), ended, open, soup)
		b, err := Open(writeZip(t, map[string]string{"database.json": data}))
		if err != nil {
			t.Fatal(err)
		}
		defer b.Close()
		report, err := Run(ctx, links, files, b, Options{NoImages: true})
		if err != nil {
			t.Fatal(err)
		}
		if imported(report, "share links") != 1 || !slices.ContainsFunc(report.Warnings, func(w string) bool {
			return strings.Contains(w, "1 share links have ended")
		}) {
			t.Errorf("report: %+v", report)
		}
		// The token is the id of Mealie's link, as its address had it.
		var token string
		var expires time.Time
		if err := links.QueryRow(ctx, "SELECT token, expires_at FROM recipe_share_links").Scan(&token, &expires); err != nil {
			t.Fatal(err)
		}
		if token != "88888888-8888-4888-8888-888888888888" || !expires.Equal(end) {
			t.Errorf("link: %s until %v, want until %v", token, expires, end)
		}
		// Only the household that was not private, in the group that was
		// not private, has public pages.
		var public []string
		rows, err := links.Query(ctx, "SELECT slug FROM households WHERE NOT private ORDER BY slug")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var slug string
			if err := rows.Scan(&slug); err != nil {
				t.Fatal(err)
			}
			public = append(public, slug)
		}
		if err := rows.Err(); err != nil || fmt.Sprint(public) != "[house]" {
			t.Errorf("households with public pages: %v, %v", public, err)
		}
	})

	t.Run("a database with data", func(t *testing.T) {
		if _, err := Run(ctx, pool, files, backup, Options{NoImages: true}); !errors.Is(err, ErrNotEmpty) {
			t.Errorf("error: %v", err)
		}
		if count("recipes") != 4 {
			t.Errorf("recipes: %d", count("recipes"))
		}
	})
}

// TestWriteIntegrations writes the plan of the test dump, so that the
// rows of the recipe actions, webhooks and notifiers fit the tables.
func TestWriteIntegrations(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	if err := database.Migrate(ctx, pool, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	p := build(testDump(t), stubFiles{}, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err := writeRows(ctx, tx, p); err != nil {
		t.Fatal(err)
	}
	for table, want := range map[string]int{"recipe_actions": 3, "webhooks": 2, "notifiers": 1} {
		var n int
		// The table names are constants of this test.
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != want {
			t.Errorf("%s: %d rows, want %d", table, n, want)
		}
	}
	var enabled bool
	var events []string
	if err := tx.QueryRow(ctx, "SELECT enabled, events FROM notifiers").Scan(&enabled, &events); err != nil || enabled || len(events) != 3 {
		t.Errorf("notifier: enabled %v, events %v, %v", enabled, events, err)
	}
}
