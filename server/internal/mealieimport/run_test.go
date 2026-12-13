package mealieimport

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/database"
	"github.com/goatcheese82/mealie/server/internal/media"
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
	if d.Other["recipe_comments"] != 1 || d.Other["users_to_recipes"] != 1 {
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

	t.Run("import", func(t *testing.T) {
		var lines []string
		report, err := Run(ctx, pool, files, backup, Options{
			NoImages: !files.CanConvertImages(), Progress: func(line string) { lines = append(lines, line) },
		})
		if err != nil {
			t.Fatal(err)
		}
		for name, want := range map[string]int{
			"groups": 1, "households": 2, "users": 2, "labels": 20, "tags": 3, "categories": 2, "tools": 2, "units": 31,
			"food substitutions": 4, "recipes": 4, "ingredient lines": 10, "steps": 4, "notes": 2, "attached files": 2,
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
		} {
			if got := count(table); got != want {
				t.Errorf("table %s: %d rows, want %d", table, got, want)
			}
		}
		if got := count("foods"); got != imported(report, "foods") || got < 500 {
			t.Errorf("foods: %d", got)
		}
		if len(report.NotImported) != 3 || len(lines) == 0 {
			t.Errorf("not imported: %+v, progress: %v", report.NotImported, lines)
		}
		if len(report.Warnings) != 1 && files.CanConvertImages() {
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

	t.Run("a database with data", func(t *testing.T) {
		if _, err := Run(ctx, pool, files, backup, Options{NoImages: true}); !errors.Is(err, ErrNotEmpty) {
			t.Errorf("error: %v", err)
		}
		if count("recipes") != 4 {
			t.Errorf("recipes: %d", count("recipes"))
		}
	})
}
