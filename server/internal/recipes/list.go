package recipes

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/goatcheese82/mealie/server/internal/filter"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// Sort is the order of a recipe list.
type Sort string

// The sort orders.
const (
	// SortRelevance puts the best matches of the search text first. It is
	// the same as SortName when there is no search text.
	SortRelevance Sort = "relevance"
	SortName      Sort = "name"
	SortCreated   Sort = "createdAt"
	SortUpdated   Sort = "updatedAt"
	// SortRating is by the average rating of the group. A recipe without
	// a rating counts as 0.
	SortRating Sort = "rating"
	// SortLastMade is by the last time the household of the actor made the
	// recipe. A recipe that it never made comes before all others.
	SortLastMade Sort = "lastMade"
	// SortRandom shuffles the list. The same seed gives the same order.
	SortRandom Sort = "random"
)

// Limits on a list query.
const (
	DefaultLimit = 50
	// MaxSearchWords is the number of words of the search text that are used.
	MaxSearchWords = 8
)

// ListQuery selects one page of the group's recipes.
type ListQuery struct {
	// Q is search text. Every word must be in the recipe's name,
	// description or ingredients.
	Q string
	// Filter is an expression in the filter language. See Fields.
	Filter string
	// Sort is empty for relevance when there is search text and name otherwise.
	Sort Sort
	// Descending reverses the order. It does nothing for relevance and random.
	Descending bool
	// Seed makes a random order repeatable. Empty picks a new seed.
	Seed   string
	Limit  int
	Cursor string
}

// Page is one page of a list.
type Page struct {
	Items []Summary
	// NextCursor is empty on the last page.
	NextCursor string
}

const tagExists = "EXISTS (SELECT 1 FROM recipe_tags x JOIN tags t ON t.id = x.tag_id WHERE x.recipe_id = r.id AND {cond})"
const categoryExists = "EXISTS (SELECT 1 FROM recipe_categories x JOIN categories t ON t.id = x.category_id WHERE x.recipe_id = r.id AND {cond})"
const toolExists = "EXISTS (SELECT 1 FROM recipe_tools x JOIN tools t ON t.id = x.tool_id WHERE x.recipe_id = r.id AND {cond})"
const foodExists = "EXISTS (SELECT 1 FROM recipe_ingredients x JOIN foods t ON t.id = x.food_id WHERE x.recipe_id = r.id AND {cond})"

const favoriteExists = "EXISTS (SELECT 1 FROM recipe_marks t WHERE t.recipe_id = r.id AND t.favorite AND {cond})"

// The marks of a recipe. {user} and {household} are the actor, see vars.
const (
	averageRating = "(SELECT avg(m.rating) FROM recipe_marks m WHERE m.recipe_id = r.id)"
	ownMark       = "FROM recipe_marks m WHERE m.recipe_id = r.id AND m.user_id = {user}::uuid"
	madeEvents    = "FROM recipe_events e WHERE e.recipe_id = r.id AND e.household_id = {household}::uuid AND e.kind = 'made'"
)

// vars are the values for the fields that are different for each person:
// the favourites and the rating of the actor, and what the household of
// the actor made.
func (a Actor) vars() filter.Vars {
	return filter.Vars{"user": a.UserID, "household": a.HouseholdID}
}

// Fields are the fields a recipe filter can use.
var Fields = filter.Schema{
	"favorite":        {Kind: filter.Bool, Column: "EXISTS (SELECT 1 " + ownMark + " AND m.favorite)"},
	"rating":          {Kind: filter.Number, Column: averageRating},
	"myRating":        {Kind: filter.Number, Column: "(SELECT m.rating " + ownMark + ")"},
	"lastMade":        {Kind: filter.Time, Column: "(SELECT max(e.happened_at) " + madeEvents + ")"},
	"timesMade":       {Kind: filter.Number, Column: "(SELECT count(*) " + madeEvents + ")"},
	"name":            {Kind: filter.Text, Column: "r.name"},
	"slug":            {Kind: filter.Text, Column: "r.slug"},
	"description":     {Kind: filter.Text, Column: "r.description"},
	"sourceUrl":       {Kind: filter.Text, Column: "r.source_url"},
	"householdId":     {Kind: filter.UUID, Column: "r.household_id"},
	"ownerId":         {Kind: filter.UUID, Column: "r.user_id"},
	"createdAt":       {Kind: filter.Time, Column: "r.created_at"},
	"updatedAt":       {Kind: filter.Time, Column: "r.updated_at"},
	"prepSeconds":     {Kind: filter.Number, Column: "r.prep_seconds"},
	"performSeconds":  {Kind: filter.Number, Column: "r.perform_seconds"},
	"totalSeconds":    {Kind: filter.Number, Column: "r.total_seconds"},
	"servings":        {Kind: filter.Number, Column: "r.servings"},
	"yieldQuantity":   {Kind: filter.Number, Column: "r.yield_quantity"},
	"public":          {Kind: filter.Bool, Column: "r.is_public"},
	"locked":          {Kind: filter.Bool, Column: "r.locked"},
	"tags.id":         {Kind: filter.UUID, Column: "t.id", Exists: tagExists},
	"tags.slug":       {Kind: filter.Text, Column: "t.slug", Exists: tagExists},
	"tags.name":       {Kind: filter.Text, Column: "t.name", Exists: tagExists},
	"categories.id":   {Kind: filter.UUID, Column: "t.id", Exists: categoryExists},
	"categories.slug": {Kind: filter.Text, Column: "t.slug", Exists: categoryExists},
	"categories.name": {Kind: filter.Text, Column: "t.name", Exists: categoryExists},
	"tools.id":        {Kind: filter.UUID, Column: "t.id", Exists: toolExists},
	"tools.slug":      {Kind: filter.Text, Column: "t.slug", Exists: toolExists},
	"tools.name":      {Kind: filter.Text, Column: "t.name", Exists: toolExists},
	"foods.id":        {Kind: filter.UUID, Column: "t.id", Exists: foodExists},
	"foods.name":      {Kind: filter.Text, Column: "t.name", Exists: foodExists},
	"foods.labelId":   {Kind: filter.UUID, Column: "t.label_id", Exists: foodExists},
	"favoritedBy.id":  {Kind: filter.UUID, Column: "t.user_id", Exists: favoriteExists},
}

// listCursor is the place of the last row of a page, and the order the
// page was made with. A cursor only works with the same order.
type listCursor struct {
	Sort Sort      `json:"s"`
	Desc bool      `json:"d,omitempty"`
	Seed string    `json:"x,omitempty"`
	Rank int32     `json:"r"`
	Text string    `json:"t"`
	Time time.Time `json:"m"`
	ID   uuid.UUID `json:"i"`
}

// escapeLike makes s match itself in a LIKE pattern.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// List returns one page of the recipes of the actor's group.
func (s *Service) List(ctx context.Context, a Actor, lq ListQuery) (Page, error) {
	if lq.Limit <= 0 {
		lq.Limit = DefaultLimit
	}
	q := strings.Join(strings.Fields(lq.Q), " ")
	sort := lq.Sort
	if sort == "" {
		sort = SortRelevance
	}
	if sort == SortRelevance && q == "" {
		sort = SortName
	}
	desc := lq.Descending && sort != SortRelevance && sort != SortRandom
	seed := lq.Seed

	var after *listCursor
	if lq.Cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(lq.Cursor)
		if err != nil {
			return Page{}, ErrBadCursor
		}
		after = &listCursor{}
		if err := json.Unmarshal(raw, after); err != nil {
			return Page{}, ErrBadCursor
		}
		if after.Sort != sort || after.Desc != desc || (seed != "" && seed != after.Seed) {
			return Page{}, ErrBadCursor
		}
		seed = after.Seed
	}
	if sort == SortRandom && seed == "" {
		buf := make([]byte, 8)
		if _, err := rand.Read(buf); err != nil {
			return Page{}, err
		}
		seed = hex.EncodeToString(buf)
	}

	args := []any{a.GroupID}
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	where := []string{"r.group_id = $1"}
	if a.Visitor {
		where = append(where, publicRecipe)
	}

	// Search: every word must be somewhere in the recipe.
	const name = "search_norm(r.name)"
	rank := "0"
	if q != "" {
		words := strings.Fields(q)
		if len(words) > MaxSearchWords {
			words = words[:MaxSearchWords]
		}
		inName := make([]string, 0, len(words))
		for _, w := range words {
			pat := "'%' || search_norm(" + arg(escapeLike(w)) + "::text) || '%'"
			inName = append(inName, name+" LIKE "+pat)
			where = append(where, "("+name+" LIKE "+pat+
				" OR search_norm(r.description) LIKE "+pat+
				" OR EXISTS (SELECT 1 FROM recipe_ingredients i LEFT JOIN foods f ON f.id = i.food_id"+
				" WHERE i.recipe_id = r.id AND (search_norm(i.note) LIKE "+pat+
				" OR search_norm(i.original_text) LIKE "+pat+
				" OR search_norm(f.name) LIKE "+pat+
				" OR search_norm(f.plural_name) LIKE "+pat+")))")
		}
		// Only the relevance order uses the rank. An argument that the
		// query does not use has no type, so do not add one.
		if sort == SortRelevance {
			whole := "search_norm(" + arg(q) + "::text)"
			pat := "search_norm(" + arg(escapeLike(q)) + "::text)"
			rank = "CASE WHEN " + name + " = " + whole + " THEN 0" +
				" WHEN " + name + " LIKE " + pat + " || '%' THEN 1" +
				" WHEN " + name + " LIKE '%' || " + pat + " || '%' THEN 2" +
				" WHEN " + strings.Join(inName, " AND ") + " THEN 3 ELSE 4 END"
		}
	}

	if strings.TrimSpace(lq.Filter) != "" {
		expr, err := filter.Parse(lq.Filter)
		if err != nil {
			return Page{}, err
		}
		compiled, err := Fields.Compile(expr, len(args)+1, time.Now(), a.vars())
		if err != nil {
			return Page{}, err
		}
		args = append(args, compiled.Args...)
		where = append(where, compiled.SQL)
	}

	// The sort key is always (rank, text, time, id). An order uses some
	// of the parts and leaves the others constant.
	keyRank, keyText, keyTime := "0", "''", "'epoch'::timestamptz"
	switch sort {
	case SortRelevance:
		keyRank, keyText = rank, name
	case SortName:
		keyText = name
	case SortCreated:
		keyTime = "r.created_at"
	case SortUpdated:
		keyTime = "r.updated_at"
	case SortRating:
		// The average in hundredths as text of 3 digits: "000" to "500".
		keyText = "lpad(round(coalesce(" + averageRating + ", 0) * 100)::int::text, 3, '0')"
	case SortLastMade:
		keyTime = "coalesce((SELECT max(e.happened_at) " +
			strings.ReplaceAll(madeEvents, "{household}", arg(a.HouseholdID)) + "), 'epoch'::timestamptz)"
	case SortRandom:
		keyText = "md5(r.id::text || " + arg(seed) + "::text)"
	default:
		return Page{}, invalid("Unknown sort order %q.", string(sort))
	}
	dir, cmp := "ASC", ">"
	if desc {
		dir, cmp = "DESC", "<"
	}
	sql := "SELECT x.id, x.k_rank, x.k_text, x.k_time FROM (" +
		"SELECT r.id, (" + keyRank + ")::int AS k_rank, " + keyText + " AS k_text, " + keyTime + " AS k_time" +
		" FROM recipes r WHERE " + strings.Join(where, " AND ") + ") x"
	if after != nil {
		sql += " WHERE (x.k_rank, x.k_text, x.k_time, x.id) " + cmp + " (" +
			arg(after.Rank) + "::int, " + arg(after.Text) + "::text, " + arg(after.Time) + "::timestamptz, " + arg(after.ID) + "::uuid)"
	}
	sql += " ORDER BY x.k_rank, x.k_text " + dir + ", x.k_time " + dir + ", x.id " + dir + " LIMIT " + arg(lq.Limit+1)

	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return Page{}, err
	}
	keys, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (listCursor, error) {
		k := listCursor{Sort: sort, Desc: desc, Seed: seed}
		err := row.Scan(&k.ID, &k.Rank, &k.Text, &k.Time)
		return k, err
	})
	if err != nil {
		return Page{}, err
	}

	var page Page
	if len(keys) > lq.Limit {
		keys = keys[:lq.Limit]
		raw, err := json.Marshal(keys[len(keys)-1])
		if err != nil {
			return Page{}, err
		}
		page.NextCursor = base64.RawURLEncoding.EncodeToString(raw)
	}
	ids := make([]uuid.UUID, len(keys))
	for i, k := range keys {
		ids[i] = k.ID
	}
	found, err := s.q.ListRecipesByIDs(ctx, store.ListRecipesByIDsParams{GroupID: a.GroupID, Ids: ids})
	if err != nil {
		return Page{}, err
	}
	byID := make(map[uuid.UUID]store.Recipe, len(found))
	for _, r := range found {
		byID[r.ID] = r
	}
	// A recipe can be deleted between the two queries. Skip it.
	ordered := make([]store.Recipe, 0, len(ids))
	for _, id := range ids {
		if r, ok := byID[id]; ok {
			ordered = append(ordered, r)
		}
	}
	page.Items, err = summarize(ctx, s.q, ordered)
	return page, err
}

// CheckFilter reports whether text is a filter that the recipe list
// accepts. The error is a *filter.Error when it is not.
func CheckFilter(text string) error {
	expr, err := filter.Parse(text)
	if err != nil {
		return err
	}
	_, err = Fields.Compile(expr, 1, time.Now(), Actor{}.vars())
	return err
}

// visitorFields are the fields of Fields that a filter of a visitor
// cannot use: they are about one person or one household, and a visitor
// is neither.
var visitorFields = []string{"favorite", "myRating", "lastMade", "timesMade", "favoritedBy.id", "ownerId", "public", "locked"}

// PublicFields are the fields that a filter of a person who is not signed
// in can use.
var PublicFields = func() filter.Schema {
	out := filter.Schema{}
	for name, f := range Fields {
		if !slices.Contains(visitorFields, name) {
			out[name] = f
		}
	}
	return out
}()

// CheckPublicFilter reports whether text is a filter that the public
// recipe list accepts. The error is a *filter.Error when it is not.
func CheckPublicFilter(text string) error {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	expr, err := filter.Parse(text)
	if err != nil {
		return err
	}
	_, err = PublicFields.Compile(expr, 1, time.Now(), Actor{}.vars())
	return err
}

// BothFilters gives the filter for the recipes that pass a and pass b. An
// empty filter passes all recipes.
func BothFilters(a, b string) string {
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return "(" + a + ") AND (" + b + ")"
}

// Summaries returns the recipes of the actor's group that have one of the
// ids, by id. An id that the group does not have is not in the answer.
func (s *Service) Summaries(ctx context.Context, a Actor, ids []uuid.UUID) (map[uuid.UUID]Summary, error) {
	out := make(map[uuid.UUID]Summary, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var (
		rows []store.Recipe
		err  error
	)
	if a.Visitor {
		rows, err = s.q.ListPublicRecipesByIDs(ctx, store.ListPublicRecipesByIDsParams{GroupID: a.GroupID, Ids: ids})
	} else {
		rows, err = s.q.ListRecipesByIDs(ctx, store.ListRecipesByIDsParams{GroupID: a.GroupID, Ids: ids})
	}
	if err != nil {
		return nil, err
	}
	list, err := summarize(ctx, s.q, rows)
	if err != nil {
		return nil, err
	}
	for _, r := range list {
		out[r.ID] = r
	}
	return out, nil
}
