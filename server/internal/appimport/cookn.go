package appimport

import (
	"io"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/goatcheese82/mealie/server/internal/scrape"
)

// The separators of the tables of Cook'n.
const (
	cooknColumn = "||||"
	cooknRow    = "!@#%^&*()"
)

// cooknTable is a table of a Cook'n export: its rows by column name.
type cooknTable []map[string]string

// cooknTables are the tables of one cookbook, by the names of their files.
type cooknTables map[string]cooknTable

// parseCookn reads a .dsv file.
func parseCookn(text string) cooknTable {
	rows := strings.Split(strings.TrimSpace(text), cooknRow)
	if len(rows) == 0 {
		return nil
	}
	head := strings.Split(rows[0], cooknColumn)
	var out cooknTable
	for _, row := range rows[1:] {
		if strings.TrimSpace(row) == "" {
			continue
		}
		cells := strings.Split(row, cooknColumn)
		m := make(map[string]string, len(head))
		for i, h := range head {
			if i < len(cells) && cells[i] != "[null]" {
				m[strings.TrimSpace(h)] = cells[i]
			}
		}
		out = append(out, m)
	}
	return out
}

// by gives the first row with the value in the column, or an empty row.
func (t cooknTable) by(column, value string) map[string]string {
	if value == "" {
		return map[string]string{}
	}
	for _, row := range t {
		if row[column] == value {
			return row
		}
	}
	return map[string]string{}
}

// readCookn reads an export of Cook'n: a zip file with the tables of a
// cookbook as .dsv files and the pictures named by their ids. A zip file
// of such zip files works too.
func readCookn(r io.ReaderAt, size int64, fn func(Recipe) error) error {
	a, err := openArchive(r, size, newBudget())
	if err != nil {
		return err
	}
	if err := cooknCookbooks(a, fn); err != nil {
		return err
	}
	for _, f := range a.withExt(".zip") {
		inner, err := a.nested(f)
		if err != nil {
			return err
		}
		if err := cooknCookbooks(inner, fn); err != nil {
			return err
		}
	}
	return nil
}

// cooknCookbooks reads each folder of the archive that has the table of recipes.
func cooknCookbooks(a *archive, fn func(Recipe) error) error {
	for _, f := range a.files {
		if path.Base(f.Name) != "temp_recipe.dsv" {
			continue
		}
		dir := path.Dir(f.Name)
		tables := cooknTables{}
		for _, t := range a.withExt(".dsv") {
			if path.Dir(t.Name) != dir {
				continue
			}
			data, err := a.read(t)
			if err != nil {
				return err
			}
			tables[strings.TrimSuffix(path.Base(t.Name), ".dsv")] = parseCookn(decode(data))
		}
		for _, row := range tables["temp_recipe"] {
			if err := fn(cooknRecipe(a, dir, tables, row)); err != nil {
				return err
			}
		}
	}
	return nil
}

func cooknRecipe(a *archive, dir string, t cooknTables, row map[string]string) Recipe {
	id := row["ID"]
	desc := t["temp_recipe_desc"].by("ID", id)
	chapter := t["temp_chapter_desc"].by("ID", desc["PARENT"])
	cookbook := t["temp_cookBook_desc"].by("ID", chapter["PARENT"])
	name := oneLine(desc["TITLE"])
	if name == "" {
		return problem("Cook'n recipe "+id, errRecipe("the recipe has no title"))
	}
	prep, cook := atof(row["PREPTIME"]), atof(row["COOKTIME"])
	yield := strings.TrimSpace(row["YIELD"])
	if yield == "" {
		yield = strings.TrimSpace(row["SERVES"])
	}
	f := scrape.Fields{
		Name: name, Description: desc["DESCRIPTION"], Yield: yield,
		PrepTime: minutesOf(prep), PerformTime: minutesOf(cook), TotalTime: minutesOf(prep + cook),
		Ingredients: cooknIngredients(t, id), Instructions: steps(row["INSTRUCTIONS"]),
	}
	var categories []string
	if c := strings.TrimSpace(strings.Trim(oneLine(cookbook["TITLE"])+" - "+oneLine(chapter["TITLE"]), " -")); c != "" {
		categories = append(categories, c)
	}
	rec := Recipe{Name: name, Draft: draft(f, nil, categories)}
	// The picture of the recipe, or else of its chapter or of its cookbook.
	for _, owner := range []string{id, desc["PARENT"], chapter["PARENT"]} {
		media := t["temp_media"].by("ENTITY_ID", owner)
		if file := inside(dir, media["ID"]); file != "" {
			if rec.Image = a.image(file); rec.Image != nil {
				break
			}
		}
	}
	return rec
}

// cooknIngredients writes the ingredients of a recipe as lines, in their order.
func cooknIngredients(t cooknTables, recipeID string) []scrape.TextLine {
	type line struct {
		order int
		text  string
	}
	var all []line
	for _, ing := range t["temp_ingredient"] {
		if ing["PARENT_ID"] != recipeID {
			continue
		}
		amount := strings.TrimSpace(ing["AMOUNT_QTY_STRING"])
		if amount == "0" {
			amount = ""
		}
		unit := t["temp_unit"].by("ID", ing["AMOUNT_UNIT"])
		food := t["temp_food"].by("ID", ing["INGREDIENT_FOOD_ID"])
		brand := t["temp_brand"].by("ID", ing["BRAND_ID"])
		plural := amountOf(amount) > 1
		parts := []string{
			amount, pick(unit["NAME"], unit["PLURAL_NAME"], plural), strings.TrimRight(strings.TrimSpace(ing["PRE_QUALIFIER"]), ","),
			pick(food["NAME"], food["PLURAL_NAME"], plural && unit["NAME"] == ""),
			strings.Trim(strings.TrimSpace(ing["POST_QUALIFIER"]), ","), brand["NAME"],
		}
		text := oneLine(strings.Join(parts, " "))
		if text == "" {
			continue
		}
		order, err := strconv.Atoi(strings.TrimSpace(ing["DISPLAY_ORDER"]))
		if err != nil {
			order = len(all) + 1<<20
		}
		all = append(all, line{order, text})
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].order < all[j].order })
	out := make([]scrape.TextLine, len(all))
	for i, l := range all {
		out[i] = scrape.TextLine{Text: l.text}
	}
	return out
}

func atof(s string) float64 {
	n, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return n
}
