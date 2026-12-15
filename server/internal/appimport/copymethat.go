package appimport

import (
	"bytes"
	"io"
	"path"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"github.com/goatcheese82/mealie/server/internal/scrape"
)

// readCopyMeThat reads an export of Copy Me That: a zip file with an HTML
// file of recipes and their pictures in the folder images.
func readCopyMeThat(r io.ReaderAt, size int64, fn func(Recipe) error) error {
	a, err := openArchive(r, size, newBudget())
	if err != nil {
		return err
	}
	for _, f := range a.withExt(".html") {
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
		doc.Find("div.recipe").EachWithBreak(func(_ int, s *goquery.Selection) bool {
			stop = fn(copyMeThatRecipe(a, dir, s))
			return stop == nil
		})
		if stop != nil {
			return stop
		}
	}
	return nil
}

func copyMeThatRecipe(a *archive, dir string, s *goquery.Selection) Recipe {
	text := func(sel string) string { return strings.TrimSpace(s.Find(sel).First().Text()) }
	name := oneLine(text("#name"))
	f := scrape.Fields{
		Name: name, Description: text("#description"),
		Ingredients:  listLines(s.Find("#recipeIngredients").First(), "recipeIngredient_subheader"),
		Instructions: listLines(s.Find("#recipeInstructions").First(), "instruction_subheader"),
		Notes:        listLines(s.Find("#recipeNotes").First(), ""),
	}
	if link, ok := s.Find("#original_link").First().Attr("href"); ok {
		f.SourceURL = webAddress(link)
	}
	// "Servings: 6", "Makes:12 cookies".
	yield := oneLine(text("#servings"))
	if _, after, ok := strings.Cut(yield, ":"); ok {
		yield = strings.TrimSpace(after)
	}
	f.Yield = yield
	var tags []string
	s.Find(".recipeCategory").Each(func(_ int, c *goquery.Selection) {
		if t := strings.TrimSpace(c.Text()); t != "" && !strings.Contains(t, "Tags:") {
			tags = append(tags, t)
		}
	})
	rec := Recipe{Name: name, Draft: draft(f, tags, nil), Rating: rating(text("#ratingValue"))}
	if src, ok := s.Find("img.recipeImage").First().Attr("src"); ok {
		if file := inside(dir, src); file != "" {
			rec.Image = a.image(file)
		}
	}
	return rec
}

// listLines reads the items of a list. An item with the class of a
// heading is the title of the next line.
func listLines(list *goquery.Selection, heading string) []scrape.TextLine {
	var out []scrape.TextLine
	title := ""
	list.Children().Each(func(_ int, li *goquery.Selection) {
		text := strings.TrimSpace(li.Text())
		switch {
		case text == "":
		case heading != "" && li.HasClass(heading):
			title = oneLine(text)
		default:
			out = append(out, scrape.TextLine{Title: title, Text: text})
			title = ""
		}
	})
	if len(out) == 0 && list.Length() > 0 && list.Children().Length() == 0 {
		return textLines(lines(list.Text()))
	}
	return out
}
