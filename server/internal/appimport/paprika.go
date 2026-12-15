package appimport

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"path"
	"strings"

	"github.com/goatcheese82/mealie/server/internal/scrape"
)

// paprikaRecipe is a .paprikarecipe file: JSON in gzip.
type paprikaRecipe struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Ingredients string   `json:"ingredients"`
	Directions  string   `json:"directions"`
	Notes       string   `json:"notes"`
	Nutrition   string   `json:"nutritional_info"`
	Servings    string   `json:"servings"`
	PrepTime    string   `json:"prep_time"`
	CookTime    string   `json:"cook_time"`
	TotalTime   string   `json:"total_time"`
	SourceURL   string   `json:"source_url"`
	ImageURL    string   `json:"image_url"`
	PhotoData   string   `json:"photo_data"`
	Categories  []string `json:"categories"`
	Rating      float64  `json:"rating"`
}

// readPaprika reads an export of Paprika 3: a zip file of .paprikarecipe
// files, or one .paprikarecipe file. Paprika has categories and no tags:
// its categories become categories and tags, as Mealie does.
func readPaprika(r io.ReaderAt, size int64, fn func(Recipe) error) error {
	if !startsAsZip(r) {
		data, err := io.ReadAll(io.NewSectionReader(r, 0, min(size, maxFileBytes)))
		if err != nil {
			return err
		}
		rec, err := paprikaFile(data, "")
		switch {
		case errors.Is(err, ErrNotExport), errors.Is(err, ErrTooLarge):
			return err
		case err != nil:
			rec = problem("", err)
		}
		return fn(rec)
	}
	a, err := openArchive(r, size, newBudget())
	if err != nil {
		return err
	}
	return paprikaArchive(a, true, fn)
}

// paprikaArchive reads the recipes of a zip file. Paprika exports a
// .paprikarecipes file, which is a zip file. A zip file of those works too.
func paprikaArchive(a *archive, top bool, fn func(Recipe) error) error {
	for _, f := range a.withExt(".paprikarecipes") {
		if !top {
			break
		}
		inner, err := a.nested(f)
		if err != nil {
			return err
		}
		if err := paprikaArchive(inner, false, fn); err != nil {
			return err
		}
	}
	for _, f := range a.withExt(".paprikarecipe") {
		name := strings.TrimSuffix(path.Base(f.Name), path.Ext(f.Name))
		data, err := a.read(f)
		if err != nil {
			return err
		}
		rec, err := paprikaFile(data, name)
		if err != nil {
			rec = problem(name, err)
		}
		if err := fn(rec); err != nil {
			return err
		}
	}
	return nil
}

// maxGzipBytes is the largest recipe in a .paprikarecipe file. Its photo is in it.
const maxGzipBytes = 64 << 20

func paprikaFile(data []byte, name string) (Recipe, error) {
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return Recipe{}, ErrNotExport
	}
	raw, err := io.ReadAll(io.LimitReader(zr, maxGzipBytes+1))
	if err != nil {
		return Recipe{}, errRecipe("the recipe file is damaged: %v", err)
	}
	if len(raw) > maxGzipBytes {
		return Recipe{}, ErrTooLarge
	}
	var p paprikaRecipe
	if err := json.Unmarshal(raw, &p); err != nil {
		return Recipe{}, errRecipe("the recipe file is not JSON: %v", err)
	}
	if strings.TrimSpace(p.Name) == "" {
		p.Name = name
	}
	f := scrape.Fields{
		Name: p.Name, Description: p.Description, Yield: p.Servings,
		PrepTime: p.PrepTime, PerformTime: p.CookTime, TotalTime: p.TotalTime,
		Ingredients: textLines(lines(p.Ingredients)), Instructions: steps(p.Directions),
		Notes: textLines([]string{p.Notes}), Nutrition: nutritionLines(p.Nutrition), SourceURL: p.SourceURL,
	}
	rec := Recipe{Name: p.Name, Rating: p.Rating}
	if p.PhotoData != "" {
		rec.Image, _ = base64.StdEncoding.DecodeString(strings.TrimSpace(p.PhotoData))
	}
	if rec.Image == nil {
		f.ImageURL = p.ImageURL
	}
	rec.Draft = draft(f, p.Categories, p.Categories)
	return rec, nil
}
