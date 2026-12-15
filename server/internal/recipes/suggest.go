package recipes

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/goatcheese82/mealie/server/internal/filter"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// Limits and defaults of a suggestion query.
const (
	DefaultSuggestions = 20
	// DefaultMaxMissing is how many foods, and how many tools, a suggested
	// recipe can need that the cook does not have.
	DefaultMaxMissing = 5
)

// SuggestQuery asks for recipes that the cook can make with the foods and
// the tools that they have.
type SuggestQuery struct {
	// FoodIDs and ToolIDs are what the cook says they have.
	FoodIDs []uuid.UUID
	ToolIDs []uuid.UUID
	// FoodsOnHand and ToolsOnHand add what the cook's household has.
	FoodsOnHand bool
	ToolsOnHand bool
	// Substitutions lets a food count as there when the cook has one of
	// its substitutes.
	Substitutions bool
	// MaxMissingFoods and MaxMissingTools are how much a recipe can need
	// that the cook does not have.
	MaxMissingFoods int
	MaxMissingTools int
	// Filter is an expression in the filter language. See Fields.
	Filter string
	Limit  int
}

// FoodRef names a food.
type FoodRef struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	PluralName string    `json:"pluralName"`
}

// Swap is a food of a recipe that the cook does not have, and the
// substitute that the cook has.
type Swap struct {
	Food       FoodRef `json:"food"`
	Substitute FoodRef `json:"substitute"`
}

// Suggestion is a recipe with what the cook needs to get for it.
type Suggestion struct {
	Recipe Summary
	// MissingFoods are the recipe's foods that the cook does not have and
	// cannot substitute.
	MissingFoods []FoodRef
	// SubstitutedFoods are the recipe's foods that a substitute covers.
	SubstitutedFoods []Swap
	// MissingTools is empty when the query names no tools.
	MissingTools []Ref
}

// substituteSQL returns a query for the substitutes of the food of
// ingredient line i that are in the list. A substitution of the line in
// this recipe comes before a substitution of the food.
func substituteSQL(list string) string {
	return `SELECT rs.substitute_food_id AS id, 0 AS level, i2.position AS line, rs.position AS place
		FROM recipe_ingredients i2 JOIN recipe_ingredient_substitutions rs ON rs.ingredient_id = i2.id
		WHERE i2.recipe_id = i.recipe_id AND i2.food_id = i.food_id AND rs.substitute_food_id = ANY(` + list + `)
		UNION ALL
		SELECT fs.substitute_food_id, 1, 0, fs.position FROM food_substitutions fs
		WHERE fs.food_id = i.food_id AND fs.substitute_food_id = ANY(` + list + `)`
}

// Suggest returns the recipes of the actor's group that fit what the cook
// has, the best fit first.
//
// The foods to match are the foods of the query. A query without foods
// and without tools matches the foods that the household has on hand, when
// FoodsOnHand is set. A suggested recipe uses one or more of the foods to
// match, itself or as a substitute, and needs at most MaxMissingFoods
// other foods. When the query names tools, the recipe also needs at most
// MaxMissingTools tools that the cook does not have.
//
// The order is: fewest missing tools, fewest missing foods, most foods
// matched, most foods matched through a substitute, name.
func (s *Service) Suggest(ctx context.Context, a Actor, sq SuggestQuery) ([]Suggestion, error) {
	if sq.Limit <= 0 {
		sq.Limit = DefaultSuggestions
	}
	if a.Visitor {
		// A visitor has no household, so nothing on hand.
		sq.FoodsOnHand, sq.ToolsOnHand = false, false
	}
	have := append([]uuid.UUID{}, sq.FoodIDs...)
	tools := append([]uuid.UUID{}, sq.ToolIDs...)
	scope := store.ListHouseholdFoodIDsParams{HouseholdID: a.HouseholdID, GroupID: a.GroupID}
	if sq.FoodsOnHand {
		onHand, err := s.q.ListHouseholdFoodIDs(ctx, scope)
		if err != nil {
			return nil, err
		}
		have = append(have, onHand...)
	}
	if sq.ToolsOnHand && len(sq.ToolIDs) > 0 {
		onHand, err := s.q.ListHouseholdToolIDs(ctx, store.ListHouseholdToolIDsParams(scope))
		if err != nil {
			return nil, err
		}
		tools = append(tools, onHand...)
	}
	match := sq.FoodIDs
	if len(sq.FoodIDs) == 0 && len(sq.ToolIDs) == 0 {
		match = have
	}
	byFoods, byTools := len(match) > 0, len(sq.ToolIDs) > 0

	args := []any{a.GroupID}
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	where := "r.group_id = $1"
	if a.Visitor {
		where += " AND " + publicRecipe
	}
	// The filter is checked also when nothing can match, so that a
	// mistake in it always gives an error.
	if strings.TrimSpace(sq.Filter) != "" {
		expr, err := filter.Parse(sq.Filter)
		if err != nil {
			return nil, err
		}
		fields := Fields
		if a.Visitor {
			fields = PublicFields
		}
		compiled, err := fields.Compile(expr, len(args)+1, time.Now(), a.vars())
		if err != nil {
			return nil, err
		}
		args = append(args, compiled.Args...)
		where += " AND " + compiled.SQL
	}
	if !byFoods && !byTools {
		return []Suggestion{}, nil
	}

	sql := ""
	foodCounts, foodJoin := "0 AS missing_foods, 0 AS matched, 0 AS substituted", ""
	missingFoods, swaps := "'[]'::json", "'[]'::json"
	if byFoods {
		haveList, matchList := arg(have)+"::uuid[]", arg(match)+"::uuid[]"
		substitute, matchSubstitute := "NULL::uuid", "false"
		if sq.Substitutions {
			substitute = "(SELECT c.id FROM (" + substituteSQL(haveList) + ") c ORDER BY c.level, c.line, c.place LIMIT 1)"
			matchSubstitute = "EXISTS (" + substituteSQL(matchList) + ")"
		}
		// needs has one row for each food of each recipe.
		sql = `WITH needs AS (
			SELECT i.recipe_id, i.food_id, min(i.position) AS position,
				i.food_id = ANY(` + haveList + `) AS have,
				i.food_id = ANY(` + matchList + `) AS matched,
				CASE WHEN i.food_id = ANY(` + haveList + `) THEN NULL ELSE ` + substitute + ` END AS substitute_id,
				` + matchSubstitute + ` AS match_substitute
			FROM recipe_ingredients i
			WHERE i.group_id = $1 AND i.food_id IS NOT NULL
			GROUP BY i.recipe_id, i.food_id
		), counts AS (
			SELECT n.recipe_id,
				count(*) FILTER (WHERE NOT n.have AND n.substitute_id IS NULL) AS missing_foods,
				count(*) FILTER (WHERE n.matched) AS matched,
				count(*) FILTER (WHERE NOT n.matched AND n.match_substitute) AS substituted
			FROM needs n GROUP BY n.recipe_id
		) `
		foodCounts = "c.missing_foods, c.matched, c.substituted"
		// A recipe without foods has no row in counts, and cannot match.
		foodJoin = " JOIN counts c ON c.recipe_id = r.id"
		const food = "json_build_object('id', f.id, 'name', f.name, 'pluralName', f.plural_name)"
		missingFoods = `coalesce((SELECT json_agg(` + food + ` ORDER BY n.position)
			FROM needs n JOIN foods f ON f.id = n.food_id
			WHERE n.recipe_id = k.id AND NOT n.have AND n.substitute_id IS NULL), '[]'::json)`
		swaps = `coalesce((SELECT json_agg(json_build_object('food', ` + food + `, 'substitute',
				json_build_object('id', u.id, 'name', u.name, 'pluralName', u.plural_name)) ORDER BY n.position)
			FROM needs n JOIN foods f ON f.id = n.food_id JOIN foods u ON u.id = n.substitute_id
			WHERE n.recipe_id = k.id AND NOT n.have), '[]'::json)`
	}
	toolCount, missingTools := "0", "'[]'::json"
	if byTools {
		toolList := arg(tools) + "::uuid[]"
		toolCount = "(SELECT count(*) FROM recipe_tools rt WHERE rt.recipe_id = r.id AND NOT (rt.tool_id = ANY(" + toolList + ")))"
		missingTools = `coalesce((SELECT json_agg(json_build_object('id', t.id, 'name', t.name, 'slug', t.slug) ORDER BY search_norm(t.name), t.id)
			FROM recipe_tools rt JOIN tools t ON t.id = rt.tool_id
			WHERE rt.recipe_id = k.id AND NOT (rt.tool_id = ANY(` + toolList + `))), '[]'::json)`
	}
	sql += `SELECT k.id, ` + missingFoods + `, ` + swaps + `, ` + missingTools + `
		FROM (
			SELECT r.id, search_norm(r.name) AS name, ` + foodCounts + `, ` + toolCount + ` AS missing_tools
			FROM recipes r` + foodJoin + ` WHERE ` + where + `
		) k
		WHERE k.missing_tools <= ` + arg(sq.MaxMissingTools) + `::int`
	if byFoods {
		sql += ` AND k.missing_foods <= ` + arg(sq.MaxMissingFoods) + `::int AND (k.matched > 0 OR k.substituted > 0)`
	}
	sql += ` ORDER BY k.missing_tools, k.missing_foods, k.matched DESC, k.substituted DESC, k.name, k.id LIMIT ` + arg(sq.Limit)

	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	type found struct {
		id                         uuid.UUID
		missingFoods, swaps, tools []byte
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (found, error) {
		var f found
		err := row.Scan(&f.id, &f.missingFoods, &f.swaps, &f.tools)
		return f, err
	})
	if err != nil {
		return nil, err
	}

	ids := make([]uuid.UUID, len(list))
	for i, f := range list {
		ids[i] = f.id
	}
	recipes, err := s.q.ListRecipesByIDs(ctx, store.ListRecipesByIDsParams{GroupID: a.GroupID, Ids: ids})
	if err != nil {
		return nil, err
	}
	summaries, err := summarize(ctx, s.q, recipes)
	if err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]Summary, len(summaries))
	for _, sum := range summaries {
		byID[sum.ID] = sum
	}
	out := make([]Suggestion, 0, len(list))
	for _, f := range list {
		// A recipe can be deleted between the two queries. Skip it.
		recipe, ok := byID[f.id]
		if !ok {
			continue
		}
		sug := Suggestion{Recipe: recipe, MissingFoods: []FoodRef{}, SubstitutedFoods: []Swap{}, MissingTools: []Ref{}}
		if err := json.Unmarshal(f.missingFoods, &sug.MissingFoods); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(f.swaps, &sug.SubstitutedFoods); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(f.tools, &sug.MissingTools); err != nil {
			return nil, err
		}
		out = append(out, sug)
	}
	return out, nil
}
