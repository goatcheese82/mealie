package mealieimport

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/filter"
	"github.com/goatcheese82/mealie/server/internal/recipes"
)

// mealieFields gives the field of a recipe filter here for each field
// that a Mealie recipe filter can have. The first fields are the ones
// that Mealie's filter form offers.
var mealieFields = map[string]string{
	"recipe_category.id":              "categories.id",
	"tags.id":                         "tags.id",
	"recipe_ingredient.food.id":       "foods.id",
	"recipe_ingredient.food.label_id": "foods.labelId",
	"tools.id":                        "tools.id",
	"household_id":                    "householdId",
	"user_id":                         "ownerId",
	"favorited_by.id":                 "favoritedBy.id",
	"rating":                          "rating",
	"total_time_seconds":              "totalSeconds",
	"last_made":                       "lastMade",
	"created_at":                      "createdAt",
	"updated_at":                      "updatedAt",

	"recipe_category.slug":        "categories.slug",
	"recipe_category.name":        "categories.name",
	"tags.slug":                   "tags.slug",
	"tags.name":                   "tags.name",
	"tools.slug":                  "tools.slug",
	"tools.name":                  "tools.name",
	"recipe_ingredient.food.name": "foods.name",
	"name":                        "name",
	"slug":                        "slug",
	"description":                 "description",
	"org_url":                     "sourceUrl",
	"date_added":                  "createdAt",
	"date_updated":                "updatedAt",
	"update_at":                   "updatedAt",
	"prep_time_seconds":           "prepSeconds",
	"perform_time_seconds":        "performSeconds",
	"recipe_servings":             "servings",
	"recipe_yield_quantity":       "yieldQuantity",
	"settings.public":             "public",
	"settings.locked":             "locked",
}

// mealieNow reads $NOW with Mealie's units: y, m (month), d, H, M
// (minute) and S.
var mealieNow = regexp.MustCompile(`^\$NOW(?:([+-])(\d{1,6})([ymdHMS]))?$`)

// nowUnits gives the unit of a $NOW offset here for each unit of Mealie.
var nowUnits = map[string]string{"y": "y", "m": "M", "d": "d", "H": "h", "M": "m", "S": "s"}

// translateFilter changes the recipe filter of a Mealie cookbook or meal
// plan rule into a filter of this server. An empty filter stays empty.
func translateFilter(text string) (string, error) {
	e, err := filter.ParseMealie(text)
	if err != nil || e == nil {
		return "", err
	}
	if e, err = translateExpr(e); err != nil {
		return "", err
	}
	out := filter.Format(e)
	if err := recipes.CheckFilter(out); err != nil {
		return "", err
	}
	return out, nil
}

func translateExpr(e filter.Expr) (filter.Expr, error) {
	switch e := e.(type) {
	case *filter.And:
		left, right, err := translatePair(e.Left, e.Right)
		return &filter.And{Left: left, Right: right}, err
	case *filter.Or:
		left, right, err := translatePair(e.Left, e.Right)
		return &filter.Or{Left: left, Right: right}, err
	case *filter.Not:
		x, err := translateExpr(e.X)
		return &filter.Not{X: x}, err
	case *filter.Cond:
		return translateCond(e)
	}
	return nil, fmt.Errorf("the filter has a part that the import does not know")
}

func translatePair(a, b filter.Expr) (filter.Expr, filter.Expr, error) {
	left, err := translateExpr(a)
	if err != nil {
		return nil, nil, err
	}
	right, err := translateExpr(b)
	return left, right, err
}

// snake writes a name as Mealie's database does: recipeCategory.id is
// recipe_category.id. Mealie accepts both forms in a filter.
func snake(name string) string {
	var b strings.Builder
	for _, r := range name {
		if unicode.IsUpper(r) {
			b.WriteByte('_')
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

func translateCond(c *filter.Cond) (filter.Expr, error) {
	name, ok := mealieFields[snake(c.Field)]
	if !ok {
		return nil, fmt.Errorf("a filter here has no field for %q", c.Field)
	}
	out := &filter.Cond{Field: name, Op: c.Op}
	kind := recipes.Fields[name].Kind
	for _, v := range c.Values {
		value, err := translateValue(kind, v.Text)
		if err != nil {
			return nil, fmt.Errorf("the value %q of %q: %w", v.Text, c.Field, err)
		}
		out.Values = append(out.Values, value)
	}
	// In Mealie a recipe that nobody made has a last-made date in the
	// year 1900, so "not made in the last 30 days" has it. Here such a
	// recipe has no date.
	if name == "lastMade" && (c.Op == filter.OpLt || c.Op == filter.OpLe || c.Op == filter.OpNe) {
		return &filter.Or{Left: out, Right: &filter.Cond{Field: name, Op: filter.OpIsNull}}, nil
	}
	return out, nil
}

// mealieTimes are the forms of a date or a time that the import reads in
// a filter. Mealie reads more forms.
var mealieTimes = []string{
	time.RFC3339Nano,
	"2006-01-02T15:04:05.999999999",
	"2006-01-02 15:04:05.999999999Z07:00",
	"2006-01-02 15:04:05.999999999",
}

// translateValue writes a value in the form that a field of the kind
// needs here. Mealie puts quotes around all values. Here only text has
// quotes.
func translateValue(kind filter.Kind, text string) (filter.Value, error) {
	text = strings.TrimSpace(text)
	switch kind {
	case filter.UUID:
		id, err := uuid.Parse(text)
		if err != nil {
			return filter.Value{}, fmt.Errorf("not an id")
		}
		return filter.Value{Text: id.String()}, nil
	case filter.Number:
		n, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return filter.Value{}, fmt.Errorf("not a number")
		}
		return filter.Value{Text: strconv.FormatFloat(n, 'f', -1, 64)}, nil
	case filter.Bool:
		switch strings.ToLower(text) {
		case "true", "1":
			return filter.Value{Text: "true"}, nil
		case "false", "0":
			return filter.Value{Text: "false"}, nil
		}
		return filter.Value{}, fmt.Errorf("not true or false")
	case filter.Time:
		if m := mealieNow.FindStringSubmatch(text); m != nil {
			return filter.Value{Text: "$NOW" + m[1] + m[2] + nowUnits[m[3]]}, nil
		}
		if day, err := time.Parse("2006-01-02", text); err == nil {
			return filter.Value{Text: day.Format("2006-01-02")}, nil
		}
		for _, layout := range mealieTimes {
			if t, err := time.Parse(layout, text); err == nil {
				return filter.Value{Text: t.UTC().Format(time.RFC3339)}, nil
			}
		}
		return filter.Value{}, fmt.Errorf("not a date that the import can read")
	}
	return filter.Value{Text: text, Quoted: true}, nil
}
