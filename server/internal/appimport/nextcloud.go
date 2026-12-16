package appimport

import (
	"encoding/json"
	"io"
	"net/url"
	"path"
	"strings"

	"github.com/goatcheese82/mealie/server/internal/scrape"
)

// readNextcloud reads an export of Nextcloud Cookbook: a zip file with a
// folder for each recipe. The folder has the recipe as schema.org JSON and
// its picture as full.jpg.
func readNextcloud(r io.ReaderAt, size int64, fn func(Recipe) error) error {
	a, err := openArchive(r, size, newBudget())
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, f := range a.withExt(".json") {
		dir := path.Dir(f.Name)
		if seen[dir] {
			continue
		}
		seen[dir] = true
		name := path.Base(dir)
		if dir == "." {
			name = strings.TrimSuffix(path.Base(f.Name), ".json")
		}
		data, err := a.read(f)
		if err != nil {
			return err
		}
		rec, err := schemaRecipe(data)
		if err != nil {
			rec = problem(name, err)
		} else {
			rec.Name = name
			rec.Image = folderImage(a, dir, "full")
			if rec.Image != nil {
				rec.Draft.ImageURL = ""
			}
		}
		if err := fn(rec); err != nil {
			return err
		}
	}
	return nil
}

// schemaRecipe reads a recipe in schema.org JSON, as a web page has it.
// Its address is its source and not the page that it is read from, so
// that the reader of no site is used.
func schemaRecipe(data []byte) (Recipe, error) {
	d, err := scrape.Parse(scrape.Page(decode(data)), "")
	if err != nil {
		return Recipe{}, errRecipe("the recipe file has no recipe: %v", err)
	}
	if d.Recipe.SourceURL == "" {
		d.Recipe.SourceURL = sourceOf(data)
	}
	d.Tags, d.Categories, d.Tools = organizers(d.Tags), organizers(d.Categories), organizers(d.Tools)
	return Recipe{Draft: d}, nil
}

// folderImage reads the picture of a recipe whose files are in a folder:
// the file with the base name and the extension of a picture.
func folderImage(a *archive, dir, base string) []byte {
	for _, ext := range []string{".jpg", ".jpeg", ".png", ".webp", ".gif", ".avif", ".heic"} {
		if img := a.image(path.Join(dir, base+ext)); img != nil {
			return img
		}
	}
	return nil
}

// sourceOf gives the "url" of schema.org recipe data, when it is a web address.
func sourceOf(data []byte) string {
	var head struct {
		URL any `json:"url"`
	}
	if json.Unmarshal(data, &head) != nil {
		return ""
	}
	s, _ := head.URL.(string)
	return webAddress(s)
}

// webAddress gives the text when it is an http or https address, and empty when not.
func webAddress(s string) string {
	s = strings.TrimSpace(s)
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(s) > 2048 {
		return ""
	}
	return s
}
