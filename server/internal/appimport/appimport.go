// Package appimport reads the export files of other recipe apps. Each
// reader gives the recipes of a file one at a time, as drafts with their
// pictures. It does no network or database work: the imports package saves
// the recipes, and the scrape service downloads a picture that the file only
// links to.
package appimport

import (
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/goatcheese82/mealie/server/internal/scrape"
)

// The apps that the server reads the exports of.
const (
	Chowdown     = "chowdown"
	Cookn        = "cookn"
	CopyMeThat   = "copymethat"
	MyRecipeBox  = "myrecipebox"
	Nextcloud    = "nextcloud"
	Paprika      = "paprika"
	PlanToEat    = "plantoeat"
	RecipeKeeper = "recipekeeper"
	Tandoor      = "tandoor"
)

// Apps are the apps in the order of their names.
var Apps = []string{Chowdown, Cookn, CopyMeThat, MyRecipeBox, Nextcloud, Paprika, PlanToEat, RecipeKeeper, Tandoor}

// Known reports whether the server reads the exports of the app.
func Known(app string) bool { return slices.Contains(Apps, app) }

// The limits of an export file. They are those of Mealie, so that an
// export that Mealie read is read here too.
const (
	// MaxRecipes is the largest number of recipes in one file.
	MaxRecipes = 10000
	// maxEntries is the largest number of files in a zip file.
	maxEntries = 100000
	// maxFileBytes is the largest file in a zip file.
	maxFileBytes = 100 << 20
	// maxTotalBytes is how much a zip file can unpack to, the zip files in it too.
	maxTotalBytes = 5 << 30
	// MaxImageBytes is the largest picture of a recipe. A larger one is left out.
	MaxImageBytes = 20 << 20
	// maxNameBytes is the longest name of a recipe that cannot be read.
	maxNameBytes = 256
)

var (
	// ErrUnknownApp means the server does not read the exports of the app.
	ErrUnknownApp = errors.New("appimport: unknown app")
	// ErrNotExport means the file is not an export of the app, or has no recipe.
	ErrNotExport = errors.New("appimport: the file is not an export of this app")
	// ErrTooLarge means the file is over a limit of the export files.
	ErrTooLarge = errors.New("appimport: the file is too large")
	// ErrTooMany means the file has more than MaxRecipes recipes.
	ErrTooMany = errors.New("appimport: the file has too many recipes")
)

// Recipe is one recipe of an export file.
type Recipe struct {
	// Name is the name of the recipe as the file has it, for the list of the import.
	Name string
	// Draft is the recipe. Its ImageURL is the address of the picture when
	// the file only links to it.
	Draft scrape.Draft
	// Image is the picture in the file, or nil.
	Image []byte
	// Rating is 0.5 to 5, or 0 for none.
	Rating float64
	// Problem says why the recipe cannot be read. The other fields but Name
	// are then empty, and the reader goes on with the next recipe.
	Problem error
}

// Read reads the export of an app and calls fn for each recipe, in the
// order of the file. An error of fn ends the reading and is returned.
// The error is ErrNotExport when the file has no recipe.
func Read(app string, r io.ReaderAt, size int64, fn func(Recipe) error) error {
	read, ok := readers[app]
	if !ok {
		return ErrUnknownApp
	}
	count := 0
	err := read(r, size, func(rec Recipe) error {
		count++
		if count > MaxRecipes {
			return ErrTooMany
		}
		rec.Name = nameOf(rec)
		if rec.Problem == nil {
			finish(&rec)
		}
		return fn(rec)
	})
	if err != nil {
		return err
	}
	if count == 0 {
		return ErrNotExport
	}
	return nil
}

type reader func(r io.ReaderAt, size int64, fn func(Recipe) error) error

var readers = map[string]reader{
	Chowdown: readChowdown, Cookn: readCookn, CopyMeThat: readCopyMeThat, MyRecipeBox: readMyRecipeBox,
	Nextcloud: readNextcloud, Paprika: readPaprika, PlanToEat: readPlanToEat, RecipeKeeper: readRecipeKeeper,
	Tandoor: readTandoor,
}

// nameOf is the name of a recipe for the list of the import.
func nameOf(rec Recipe) string {
	name := rec.Name
	if name == "" {
		name = rec.Draft.Recipe.Name
	}
	name = clip(oneLine(name), maxNameBytes)
	if name == "" {
		return "Untitled recipe"
	}
	return name
}

// finish gives a recipe the name of the list when it has none, and drops a
// picture that is too large or is not a picture.
func finish(rec *Recipe) {
	if rec.Draft.Recipe.Name == "" {
		rec.Draft.Recipe.Name = rec.Name
	}
	if len(rec.Image) > MaxImageBytes || !isImage(rec.Image) {
		rec.Image = nil
	}
	if rec.Rating < 0.5 || rec.Rating > 5 {
		rec.Rating = 0
	} else {
		// The ratings of a recipe go in steps of a half.
		rec.Rating = float64(int(rec.Rating*2+0.5)) / 2
	}
}

// problem is a recipe that cannot be read.
func problem(name string, err error) Recipe {
	return Recipe{Name: name, Problem: err}
}

// errRecipe is why one recipe of a file cannot be read.
func errRecipe(format string, args ...any) error {
	return fmt.Errorf("appimport: "+format, args...)
}
