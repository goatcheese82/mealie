package appimport

import (
	"bytes"
	"io"
	"path"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"github.com/goatcheese82/mealie/server/internal/scrape"
)

// readRecipeKeeper reads an export of Recipe Keeper: a zip file with
// recipes.html and the pictures in the folder images.
func readRecipeKeeper(r io.ReaderAt, size int64, fn func(Recipe) error) error {
	a, err := openArchive(r, size, newBudget())
	if err != nil {
		return err
	}
	for _, f := range a.files {
		if path.Base(f.Name) != "recipes.html" {
			continue
		}
		data, err := a.read(f)
		if err != nil {
			return err
		}
		doc, err := goquery.NewDocumentFromReader(bytes.NewReader([]byte(decode(data))))
		if err != nil {
			continue
		}
		dir := path.Dir(f.Name)
		var stop error
		doc.Find("div.recipe-details").EachWithBreak(func(_ int, s *goquery.Selection) bool {
			stop = fn(recipeKeeperRecipe(a, dir, s))
			return stop == nil
		})
		if stop != nil {
			return stop
		}
	}
	return nil
}

func recipeKeeperRecipe(a *archive, dir string, s *goquery.Selection) Recipe {
	// A value is the content of a meta element, or the text of another one.
	prop := func(name string) *goquery.Selection { return s.Find(`[itemprop="` + name + `"]`) }
	value := func(name string) string {
		el := prop(name).First()
		if goquery.NodeName(el) == "meta" {
			return strings.TrimSpace(el.AttrOr("content", ""))
		}
		return strings.TrimSpace(el.Text())
	}
	all := func(name string) []string {
		var out []string
		prop(name).Each(func(_ int, el *goquery.Selection) {
			v := el.AttrOr("content", "")
			if goquery.NodeName(el) != "meta" {
				v = el.Text()
			}
			out = append(out, v)
		})
		return out
	}
	paragraphText := func(name string) []string {
		var out []string
		prop(name).First().Find("p").Each(func(_ int, p *goquery.Selection) {
			if t := strings.TrimSpace(p.Text()); t != "" {
				out = append(out, t)
			}
		})
		if out == nil {
			out = lines(prop(name).First().Text())
		}
		return out
	}
	name := oneLine(value("name"))
	var instructions []string
	for _, step := range paragraphText("recipeDirections") {
		instructions = append(instructions, stripNumber(step))
	}
	f := scrape.Fields{
		Name: name, Yield: value("recipeYield"),
		PrepTime: duration(value("prepTime")), PerformTime: duration(value("cookTime")), TotalTime: duration(value("totalTime")),
		Ingredients: textLines(paragraphText("recipeIngredients")), Instructions: textLines(instructions),
		Notes: textLines([]string{strings.Join(paragraphText("recipeNotes"), "\n")}), Nutrition: map[string]string{},
	}
	if link := prop("recipeSource").Find("a").First(); link.Length() > 0 {
		f.SourceURL = webAddress(link.AttrOr("href", ""))
	} else {
		f.SourceURL = webAddress(value("recipeSource"))
	}
	s.Find(`[itemprop^="recipeNut"]`).Each(func(_ int, el *goquery.Selection) {
		key := nutrient(strings.TrimPrefix(el.AttrOr("itemprop", ""), "recipeNut"))
		v := strings.TrimSpace(el.AttrOr("content", el.Text()))
		if key != "" && v != "" {
			f.Nutrition[key] = v
		}
	})
	rec := Recipe{Name: name, Draft: draft(f, all("recipeCourse"), all("recipeCategory")), Rating: rating(value("recipeRating"))}
	if src, ok := prop("photo0").First().Attr("src"); ok {
		rec.Image = a.image(inside(dir, src))
	} else if src, ok := s.Find("img.recipe-photo").First().Attr("src"); ok {
		rec.Image = a.image(inside(dir, src))
	}
	return rec
}
