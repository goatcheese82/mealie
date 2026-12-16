package appimport

import (
	"fmt"
	"io"
	"path"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/goatcheese82/mealie/server/internal/scrape"
)

// chowdownRecipe is the front matter of a recipe of Chowdown.
type chowdownRecipe struct {
	Title       string `yaml:"title"`
	Image       string `yaml:"image"`
	Tags        any    `yaml:"tags"`
	Ingredients any    `yaml:"ingredients"`
	Directions  any    `yaml:"directions"`
	Prep        string `yaml:"prep"`
	Cook        string `yaml:"cook"`
	Yield       string `yaml:"yield"`
}

// readChowdown reads a Chowdown site in a zip file: the recipes are
// Markdown files with YAML front matter in the folder _recipes, and their
// pictures are in the folder images next to it.
func readChowdown(r io.ReaderAt, size int64, fn func(Recipe) error) error {
	a, err := openArchive(r, size, newBudget())
	if err != nil {
		return err
	}
	for _, f := range a.withExt(".md") {
		dir := path.Dir(f.Name)
		if path.Base(dir) != "_recipes" {
			continue
		}
		name := strings.TrimSuffix(path.Base(f.Name), ".md")
		data, err := a.read(f)
		if err != nil {
			return err
		}
		rec, err := chowdownFile(decode(data))
		if err != nil {
			rec = problem(name, err)
		} else if c := rec.Draft; c.ImageURL != "" {
			// The front matter names a file in the folder images.
			if file := inside(path.Join(path.Dir(dir), "images"), c.ImageURL); file != "" {
				rec.Image = a.image(file)
			}
			rec.Draft.ImageURL = webAddress(c.ImageURL)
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

// chowdownFile reads a recipe: the front matter between two lines "---",
// and the text after it, which is the description.
func chowdownFile(text string) (Recipe, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	rest, ok := strings.CutPrefix(strings.TrimLeft(text, "\n"), "---\n")
	if !ok {
		return Recipe{}, errRecipe("the file has no front matter")
	}
	front, body, _ := strings.Cut(rest, "\n---")
	var c chowdownRecipe
	if err := yaml.Unmarshal([]byte(front), &c); err != nil {
		return Recipe{}, errRecipe("the front matter is not YAML: %v", err)
	}
	if strings.TrimSpace(c.Title) == "" {
		return Recipe{}, errRecipe("the recipe has no title")
	}
	f := scrape.Fields{
		Name: c.Title, Description: strings.TrimSpace(body), Yield: c.Yield,
		PrepTime: minutes(c.Prep), PerformTime: minutes(c.Cook),
		Ingredients: sections(c.Ingredients), Instructions: sections(c.Directions),
	}
	var tags []string
	switch t := c.Tags.(type) {
	case string:
		tags = split(t, ",")
	case []any:
		for _, v := range t {
			tags = append(tags, fmt.Sprint(v))
		}
	}
	d := draft(f, tags, nil)
	d.ImageURL = strings.TrimSpace(c.Image)
	return Recipe{Name: c.Title, Draft: d}, nil
}

// sections reads a list of YAML: text, a list of lines, or a list where an
// item is a heading with its own list.
func sections(v any) []scrape.TextLine {
	var out []scrape.TextLine
	switch t := v.(type) {
	case string:
		return textLines(lines(t))
	case []any:
		for _, item := range t {
			switch it := item.(type) {
			case map[string]any:
				for heading, inner := range it {
					part := sections(inner)
					if len(part) > 0 {
						part[0].Title = heading
					}
					out = append(out, part...)
				}
			case nil:
			default:
				if s := strings.TrimSpace(fmt.Sprint(it)); s != "" {
					out = append(out, scrape.TextLine{Text: s})
				}
			}
		}
	}
	return out
}
