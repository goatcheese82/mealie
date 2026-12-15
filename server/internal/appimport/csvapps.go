package appimport

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"strings"

	"github.com/goatcheese82/mealie/server/internal/scrape"
)

// maxCSVBytes is the largest CSV file of recipes.
const maxCSVBytes = maxFileBytes

// csvRows reads the rows of a CSV file with a header line, or of the CSV
// files in a zip file, by column name.
func csvRows(r io.ReaderAt, size int64, fn func(row map[string]string) error) error {
	if !startsAsZip(r) {
		if size > maxCSVBytes {
			return ErrTooLarge
		}
		data, err := io.ReadAll(io.NewSectionReader(r, 0, size))
		if err != nil {
			return err
		}
		return csvFile(data, fn)
	}
	a, err := openArchive(r, size, newBudget())
	if err != nil {
		return err
	}
	exts := append(a.withExt(".csv"), a.withExt(".txt")...)
	for _, f := range exts {
		data, err := a.read(f)
		if err != nil {
			return err
		}
		if err := csvFile(data, fn); err != nil && !errors.Is(err, ErrNotExport) {
			return err
		}
	}
	return nil
}

func csvFile(data []byte, fn func(row map[string]string) error) error {
	cr := csv.NewReader(bytes.NewReader([]byte(decode(data))))
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	head, err := cr.Read()
	if err != nil {
		return ErrNotExport
	}
	for i := range head {
		head[i] = strings.TrimSpace(head[i])
	}
	for {
		cells, err := cr.Read()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return ErrNotExport
		}
		row := make(map[string]string, len(head))
		for i, h := range head {
			if i < len(cells) && h != "" {
				row[h] = cells[i]
			}
		}
		if err := fn(row); err != nil {
			return err
		}
	}
}

// readMyRecipeBox reads the CSV export of My Recipe Box.
func readMyRecipeBox(r io.ReaderAt, size int64, fn func(Recipe) error) error {
	return csvRows(r, size, func(row map[string]string) error {
		if _, ok := row["title"]; !ok {
			return ErrNotExport
		}
		name := oneLine(row["title"])
		if name == "" {
			return nil
		}
		notes := strings.TrimSpace(row["notes"])
		source := webAddress(row["source"])
		if video := webAddress(row["video"]); video != "" {
			// A video is the source of a recipe without one, and a note of the others.
			if source == "" {
				source = video
			} else {
				notes = strings.TrimSpace(notes + "\n" + video)
			}
		}
		f := scrape.Fields{
			Name: name, Description: row["description"], Yield: row["quantity"],
			PrepTime: minutes(row["preparationTime"]), PerformTime: minutes(row["cookingTime"]), TotalTime: minutes(row["totalTime"]),
			Ingredients: textLines(lines(row["ingredients"])), Instructions: textLines(paragraphsOrLines(row["instructions"])),
			Notes: textLines(lines(notes)), Nutrition: nutritionLines(row["nutrition"]), SourceURL: source,
			ImageURL: webAddress(row["originalPicture"]),
		}
		return fn(Recipe{
			Name: name, Draft: draft(f, split(row["tags"], ";"), split(row["categories"], ";")), Rating: rating(row["rating"]),
		})
	})
}

// paragraphsOrLines gives the paragraphs of the text, or its lines when it has one paragraph.
func paragraphsOrLines(s string) []string {
	if p := paragraphs(s); len(p) > 1 {
		return p
	}
	return lines(s)
}

// planToEatNutrients are the columns of nutrients of Plan to Eat.
var planToEatNutrients = []string{"Calories", "Fat", "Saturated Fat", "Cholesterol", "Sodium", "Sugar", "Carbohydrate", "Fiber", "Protein"}

// readPlanToEat reads the CSV export of Plan to Eat, or a zip file with it.
// A line of the ingredients that starts with a comma is a heading.
func readPlanToEat(r io.ReaderAt, size int64, fn func(Recipe) error) error {
	return csvRows(r, size, func(row map[string]string) error {
		if _, ok := row["Title"]; !ok {
			return ErrNotExport
		}
		name := oneLine(row["Title"])
		if name == "" {
			return nil
		}
		var ingredients []scrape.TextLine
		title := ""
		for _, l := range lines(row["Ingredients"]) {
			if heading, ok := strings.CutPrefix(l, ","); ok {
				title = oneLine(heading)
				continue
			}
			ingredients = append(ingredients, scrape.TextLine{Title: title, Text: l})
			title = ""
		}
		yield := row["Servings"]
		if strings.TrimSpace(yield) == "" {
			yield = row["Yield"]
		}
		f := scrape.Fields{
			Name: name, Description: row["Description"], Yield: yield,
			PrepTime: minutes(row["Prep Time"]), PerformTime: minutes(row["Cook Time"]), TotalTime: minutes(row["Total Time"]),
			Ingredients: ingredients, Instructions: textLines(paragraphsOrLines(row["Directions"])),
			Nutrition: map[string]string{}, SourceURL: webAddress(row["Url"]), ImageURL: webAddress(row["Photo Url"]),
		}
		if note := strings.TrimSpace(row["Notes"]); note != "" {
			f.Notes = textLines([]string{note})
		}
		for _, col := range planToEatNutrients {
			if v := strings.TrimSpace(row[col]); v != "" {
				f.Nutrition[nutrient(col)] = v
			}
		}
		var categories []string
		for _, col := range []string{"Course", "Cuisine"} {
			if v := strings.TrimSpace(row[col]); v != "" {
				categories = append(categories, v)
			}
		}
		tags := split(row["Tags"], ",")
		if v := strings.TrimSpace(row["Main Ingredient"]); v != "" {
			tags = append(tags, v)
		}
		return fn(Recipe{Name: name, Draft: draft(f, tags, categories), Rating: rating(row["Rating"])})
	})
}
