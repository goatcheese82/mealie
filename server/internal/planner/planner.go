// Package planner keeps the meal plan of a household: the entries of each
// day, and the rules for the recipes that it picks at random.
package planner

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// Errors that the API maps to HTTP statuses.
var (
	ErrNotFound = errors.New("planner: not found")
	// ErrBadRecipe means that the recipe of an entry is not in the group.
	ErrBadRecipe = errors.New("planner: the recipe does not exist")
	// ErrNoContent means that an entry has no recipe and no title.
	ErrNoContent = errors.New("planner: an entry needs a recipe or a title")
	// ErrNoMatch means that no recipe fits the rules for a random entry.
	ErrNoMatch = errors.New("planner: no recipe fits the rules")
	// ErrChanged means that the lists of a new order are not the lists that the plan has now.
	ErrChanged = errors.New("planner: the entries changed")
	// ErrBadOrder means that a new order names a list or an entry two times.
	ErrBadOrder = errors.New("planner: a list or an entry is in the order two times")
	// ErrRange means that a range of days ends before it starts, or is too long.
	ErrRange = errors.New("planner: the range of days is not valid")
	// ErrNoFilter means that a rule has no filter.
	ErrNoFilter = errors.New("planner: a rule needs a filter")
	// ErrTooManyRules means that the household has the most rules it can have.
	ErrTooManyRules = errors.New("planner: too many rules")
)

// Limits.
const (
	// MaxRangeDays is the longest range of one list request.
	MaxRangeDays = 371
	// MaxEntries is the most entries in the answer of one list request.
	MaxEntries = 5000
	// MaxRules is the most rules of one household.
	MaxRules = 100
	MaxTitle = 256
	MaxNote  = 2000
	// MaxFilter is the longest filter of a rule.
	MaxFilter = 2000
	// weekDays is how many days after its first day a week entry ends.
	weekDays = 6
)

// EntryType is the meal that an entry is for.
type EntryType string

// The entry types, in the order of a day.
const (
	Breakfast EntryType = "breakfast"
	Lunch     EntryType = "lunch"
	Dinner    EntryType = "dinner"
	Side      EntryType = "side"
	Snack     EntryType = "snack"
	Drink     EntryType = "drink"
	Dessert   EntryType = "dessert"
)

// EntryTypes are all entry types, in the order of a day.
var EntryTypes = []EntryType{Breakfast, Lunch, Dinner, Side, Snack, Drink, Dessert}

// Weekdays are the names of the days that a rule can be for. time.Weekday
// is the index.
var Weekdays = []string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"}

func rank(t EntryType) int {
	if i := slices.Index(EntryTypes, t); i >= 0 {
		return i
	}
	return len(EntryTypes)
}

// Day returns the calendar day of t, without a time and a zone.
func Day(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// Entry is one entry of a plan.
type Entry struct {
	store.MealPlanEntry
	// Recipe is nil for an entry that has only a title.
	Recipe *recipes.Summary
}

// WholeWeek reports whether the entry is for a week and not for one day.
func (e Entry) WholeWeek() bool { return e.EndDay != nil }

// EntryInput is what a person writes for an entry.
type EntryInput struct {
	Day time.Time
	// WholeWeek makes an entry for the 7 days that start on Day.
	WholeWeek bool
	Type      EntryType
	Title     string
	Note      string
	RecipeID  *uuid.UUID
	// Scale is 1 when it is 0.
	Scale float64
}

func (in *EntryInput) clean() error {
	in.Title = strings.TrimSpace(in.Title)
	in.Note = strings.TrimSpace(in.Note)
	if in.RecipeID == nil && in.Title == "" {
		return ErrNoContent
	}
	if in.Scale == 0 {
		in.Scale = 1
	}
	y, m, d := in.Day.Date()
	in.Day = Day(y, m, d)
	return nil
}

func endDay(day time.Time, week bool) *time.Time {
	if !week {
		return nil
	}
	end := day.AddDate(0, 0, weekDays)
	return &end
}

// Service reads and writes meal plans.
type Service struct {
	pool    *pgxpool.Pool
	q       *store.Queries
	recipes *recipes.Service
}

// New returns a Service.
func New(pool *pgxpool.Pool, recipeSvc *recipes.Service) *Service {
	return &Service{pool: pool, q: store.New(pool), recipes: recipeSvc}
}

func mapErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "23503" && pgErr.ConstraintName == "meal_plan_entries_recipe_fkey":
			return ErrBadRecipe
		case pgErr.Code == "23514" && pgErr.ConstraintName == "meal_plan_entries_content_check":
			return ErrNoContent
		}
	}
	return err
}

// locked runs fn in a transaction that is the only one that changes the
// plan of the household.
func (s *Service) locked(ctx context.Context, householdID uuid.UUID, fn func(q *store.Queries) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.LockMealPlan(ctx, householdID); err != nil {
			return err
		}
		return fn(q)
	})
}

// withRecipes adds the recipes to the rows.
func (s *Service) withRecipes(ctx context.Context, a recipes.Actor, rows []store.MealPlanEntry) ([]Entry, error) {
	var ids []uuid.UUID
	for _, r := range rows {
		if r.RecipeID != nil && !slices.Contains(ids, *r.RecipeID) {
			ids = append(ids, *r.RecipeID)
		}
	}
	found, err := s.recipes.Summaries(ctx, a, ids)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, len(rows))
	for i, r := range rows {
		out[i] = Entry{MealPlanEntry: r}
		if r.RecipeID != nil {
			if summary, ok := found[*r.RecipeID]; ok {
				out[i].Recipe = &summary
			}
		}
	}
	return out, nil
}

func (s *Service) one(ctx context.Context, a recipes.Actor, row store.MealPlanEntry) (Entry, error) {
	list, err := s.withRecipes(ctx, a, []store.MealPlanEntry{row})
	if err != nil {
		return Entry{}, err
	}
	return list[0], nil
}

// List returns the entries of the household from the day from to the day
// to: the entries of those days, and the entries of each week that has one
// of those days. The order is by day, the week entries of a day first,
// then by position.
func (s *Service) List(ctx context.Context, a recipes.Actor, from, to time.Time) ([]Entry, error) {
	if to.Before(from) || to.Sub(from) > MaxRangeDays*24*time.Hour {
		return nil, ErrRange
	}
	rows, err := s.q.ListMealPlanEntries(ctx, store.ListMealPlanEntriesParams{
		HouseholdID: a.HouseholdID, FromDay: from, ToDay: to, MaxRows: MaxEntries,
	})
	if err != nil {
		return nil, err
	}
	return s.withRecipes(ctx, a, rows)
}

// Get returns one entry of the household.
func (s *Service) Get(ctx context.Context, a recipes.Actor, id uuid.UUID) (Entry, error) {
	row, err := s.q.GetMealPlanEntry(ctx, store.GetMealPlanEntryParams{ID: id, HouseholdID: a.HouseholdID})
	if err != nil {
		return Entry{}, mapErr(err)
	}
	return s.one(ctx, a, row)
}

// insertAt gives the place of a new entry in a list. The entry goes after
// the last entry of its type. When the list has none, it goes before the
// first entry of a later type, so a new list is in the order of a day and a
// list that a person put in order stays as it is.
func insertAt(list []EntryType, t EntryType) int {
	for i := len(list) - 1; i >= 0; i-- {
		if list[i] == t {
			return i + 1
		}
	}
	for i, other := range list {
		if rank(other) > rank(t) {
			return i
		}
	}
	return len(list)
}

// makeRoom puts the ids of a list in order with a gap at the place of a
// new entry of the type, and returns the place.
func makeRoom(ctx context.Context, q *store.Queries, householdID uuid.UUID, day time.Time, week bool, t EntryType) (int32, error) {
	list, err := q.ListMealPlanBucket(ctx, store.ListMealPlanBucketParams{HouseholdID: householdID, Day: day, Week: week})
	if err != nil {
		return 0, err
	}
	types := make([]EntryType, len(list))
	for i, row := range list {
		types[i] = EntryType(row.EntryType)
	}
	at := insertAt(types, t)
	// The gap is an id that no entry has, so the entries after it move one place.
	ids := make([]uuid.UUID, 0, len(list)+1)
	for i, row := range list {
		if i == at {
			ids = append(ids, uuid.Nil)
		}
		ids = append(ids, row.ID)
	}
	if err := q.SetMealPlanPositions(ctx, store.SetMealPlanPositionsParams{HouseholdID: householdID, Ids: ids}); err != nil {
		return 0, err
	}
	return int32(at), nil
}

// closeGap gives the entries of a list the positions 0, 1, 2 and so on.
func closeGap(ctx context.Context, q *store.Queries, householdID uuid.UUID, day time.Time, week bool) error {
	list, err := q.ListMealPlanBucket(ctx, store.ListMealPlanBucketParams{HouseholdID: householdID, Day: day, Week: week})
	if err != nil {
		return err
	}
	ids := make([]uuid.UUID, len(list))
	for i, row := range list {
		ids[i] = row.ID
	}
	return q.SetMealPlanPositions(ctx, store.SetMealPlanPositionsParams{HouseholdID: householdID, Ids: ids})
}

// Create adds an entry to the plan of the actor's household.
func (s *Service) Create(ctx context.Context, a recipes.Actor, in EntryInput) (Entry, error) {
	if err := in.clean(); err != nil {
		return Entry{}, err
	}
	var row store.MealPlanEntry
	err := s.locked(ctx, a.HouseholdID, func(q *store.Queries) error {
		at, err := makeRoom(ctx, q, a.HouseholdID, in.Day, in.WholeWeek, in.Type)
		if err != nil {
			return err
		}
		userID := a.UserID
		row, err = q.CreateMealPlanEntry(ctx, store.CreateMealPlanEntryParams{
			GroupID: a.GroupID, HouseholdID: a.HouseholdID, UserID: &userID,
			Day: in.Day, EndDay: endDay(in.Day, in.WholeWeek), EntryType: string(in.Type), Position: at,
			Title: in.Title, Note: in.Note, RecipeID: in.RecipeID, RecipeScale: in.Scale,
		})
		return err
	})
	if err != nil {
		return Entry{}, mapErr(err)
	}
	return s.one(ctx, a, row)
}

// Update changes an entry. An entry that goes to another day, or between a
// day and its week, gets a place in the new list as a new entry does.
func (s *Service) Update(ctx context.Context, a recipes.Actor, id uuid.UUID, in EntryInput) (Entry, error) {
	if err := in.clean(); err != nil {
		return Entry{}, err
	}
	var row store.MealPlanEntry
	err := s.locked(ctx, a.HouseholdID, func(q *store.Queries) error {
		old, err := q.GetMealPlanEntry(ctx, store.GetMealPlanEntryParams{ID: id, HouseholdID: a.HouseholdID})
		if err != nil {
			return err
		}
		at := old.Position
		moves := !old.Day.Equal(in.Day) || (old.EndDay != nil) != in.WholeWeek
		if moves {
			if at, err = makeRoom(ctx, q, a.HouseholdID, in.Day, in.WholeWeek, in.Type); err != nil {
				return err
			}
		}
		row, err = q.UpdateMealPlanEntry(ctx, store.UpdateMealPlanEntryParams{
			ID: id, HouseholdID: a.HouseholdID,
			Day: in.Day, EndDay: endDay(in.Day, in.WholeWeek), EntryType: string(in.Type), Position: at,
			Title: in.Title, Note: in.Note, RecipeID: in.RecipeID, RecipeScale: in.Scale,
		})
		if err != nil || !moves {
			return err
		}
		return closeGap(ctx, q, a.HouseholdID, old.Day, old.EndDay != nil)
	})
	if err != nil {
		return Entry{}, mapErr(err)
	}
	return s.one(ctx, a, row)
}

// Delete removes an entry.
func (s *Service) Delete(ctx context.Context, a recipes.Actor, id uuid.UUID) error {
	err := s.locked(ctx, a.HouseholdID, func(q *store.Queries) error {
		old, err := q.DeleteMealPlanEntry(ctx, store.DeleteMealPlanEntryParams{ID: id, HouseholdID: a.HouseholdID})
		if err != nil {
			return err
		}
		return closeGap(ctx, q, a.HouseholdID, old.Day, old.EndDay != nil)
	})
	return mapErr(err)
}

// ListOrder is the new order of one list: a day, or the week that starts
// on the day.
type ListOrder struct {
	Day       time.Time
	WholeWeek bool
	EntryIDs  []uuid.UUID
}

// Reorder gives lists a new order. An entry can go from one list to
// another. The order must name each entry that the lists have now one
// time: if another person changed a list in the meantime, the error is
// ErrChanged and nothing moves.
func (s *Service) Reorder(ctx context.Context, a recipes.Actor, lists []ListOrder) error {
	type bucket struct {
		Day  string `json:"day"`
		Week bool   `json:"week"`
	}
	type placed struct {
		ID       uuid.UUID `json:"id"`
		Day      string    `json:"day"`
		Week     bool      `json:"week"`
		Position int       `json:"position"`
	}
	var (
		buckets []bucket
		rows    []placed
		want    = map[uuid.UUID]bool{}
	)
	for _, l := range lists {
		b := bucket{Day: l.Day.Format(time.DateOnly), Week: l.WholeWeek}
		if slices.Contains(buckets, b) {
			return ErrBadOrder
		}
		buckets = append(buckets, b)
		for i, id := range l.EntryIDs {
			if want[id] {
				return ErrBadOrder
			}
			want[id] = true
			rows = append(rows, placed{ID: id, Day: b.Day, Week: b.Week, Position: i})
		}
	}
	if len(buckets) == 0 {
		return nil
	}
	bucketsJSON, err := json.Marshal(buckets)
	if err != nil {
		return err
	}
	rowsJSON, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	return s.locked(ctx, a.HouseholdID, func(q *store.Queries) error {
		have, err := q.ListMealPlanBuckets(ctx, store.ListMealPlanBucketsParams{HouseholdID: a.HouseholdID, Lists: bucketsJSON})
		if err != nil {
			return err
		}
		if len(have) != len(want) {
			return ErrChanged
		}
		for _, id := range have {
			if !want[id] {
				return ErrChanged
			}
		}
		if len(rows) == 0 {
			return nil
		}
		return q.PlaceMealPlanEntries(ctx, store.PlaceMealPlanEntriesParams{HouseholdID: a.HouseholdID, Rows: rowsJSON})
	})
}

// Random adds an entry with a recipe that the server picks. The recipe
// fits all rules of the household for the weekday and the entry type. An
// entry for a week uses only the rules for every day, because it is not on
// one weekday.
func (s *Service) Random(ctx context.Context, a recipes.Actor, day time.Time, wholeWeek bool, t EntryType) (Entry, error) {
	var weekday *string
	if !wholeWeek {
		weekday = &Weekdays[day.Weekday()]
	}
	entryType := string(t)
	rules, err := s.q.ListMealPlanRulesFor(ctx, store.ListMealPlanRulesForParams{
		HouseholdID: a.HouseholdID, Weekday: weekday, EntryType: &entryType,
	})
	if err != nil {
		return Entry{}, err
	}
	filters := make([]string, len(rules))
	for i, r := range rules {
		filters[i] = "(" + r.Filter + ")"
	}
	page, err := s.recipes.List(ctx, a, recipes.ListQuery{
		Filter: strings.Join(filters, " AND "), Sort: recipes.SortRandom, Limit: 1,
	})
	if err != nil {
		return Entry{}, err
	}
	if len(page.Items) == 0 {
		return Entry{}, ErrNoMatch
	}
	return s.Create(ctx, a, EntryInput{Day: day, WholeWeek: wholeWeek, Type: t, RecipeID: &page.Items[0].ID})
}

// RuleInput is what a person writes for a rule.
type RuleInput struct {
	// Weekday is a name from Weekdays, or empty for every day.
	Weekday string
	// Type is empty for every meal.
	Type EntryType
	// Filter is an expression in the filter language of the recipe list.
	Filter string
}

func (in RuleInput) columns() (weekday, entryType *string, filter string, err error) {
	filter = strings.TrimSpace(in.Filter)
	if filter == "" {
		return nil, nil, "", ErrNoFilter
	}
	if err := recipes.CheckFilter(filter); err != nil {
		return nil, nil, "", err
	}
	if in.Weekday != "" {
		weekday = &in.Weekday
	}
	if in.Type != "" {
		t := string(in.Type)
		entryType = &t
	}
	return weekday, entryType, filter, nil
}

// Rules returns the rules of the household, the oldest first.
func (s *Service) Rules(ctx context.Context, a recipes.Actor) ([]store.MealPlanRule, error) {
	return s.q.ListMealPlanRules(ctx, a.HouseholdID)
}

// Rule returns one rule of the household.
func (s *Service) Rule(ctx context.Context, a recipes.Actor, id uuid.UUID) (store.MealPlanRule, error) {
	r, err := s.q.GetMealPlanRule(ctx, store.GetMealPlanRuleParams{ID: id, HouseholdID: a.HouseholdID})
	return r, mapErr(err)
}

// CreateRule adds a rule. The filter must be one that the recipe list accepts.
func (s *Service) CreateRule(ctx context.Context, a recipes.Actor, in RuleInput) (store.MealPlanRule, error) {
	weekday, entryType, filter, err := in.columns()
	if err != nil {
		return store.MealPlanRule{}, err
	}
	var rule store.MealPlanRule
	err = s.locked(ctx, a.HouseholdID, func(q *store.Queries) error {
		n, err := q.CountMealPlanRules(ctx, a.HouseholdID)
		if err != nil {
			return err
		}
		if n >= MaxRules {
			return ErrTooManyRules
		}
		rule, err = q.CreateMealPlanRule(ctx, store.CreateMealPlanRuleParams{
			GroupID: a.GroupID, HouseholdID: a.HouseholdID, Weekday: weekday, EntryType: entryType, Filter: filter,
		})
		return err
	})
	return rule, mapErr(err)
}

// UpdateRule changes a rule.
func (s *Service) UpdateRule(ctx context.Context, a recipes.Actor, id uuid.UUID, in RuleInput) (store.MealPlanRule, error) {
	weekday, entryType, filter, err := in.columns()
	if err != nil {
		return store.MealPlanRule{}, err
	}
	rule, err := s.q.UpdateMealPlanRule(ctx, store.UpdateMealPlanRuleParams{
		ID: id, HouseholdID: a.HouseholdID, Weekday: weekday, EntryType: entryType, Filter: filter,
	})
	return rule, mapErr(err)
}

// DeleteRule removes a rule.
func (s *Service) DeleteRule(ctx context.Context, a recipes.Actor, id uuid.UUID) error {
	n, err := s.q.DeleteMealPlanRule(ctx, store.DeleteMealPlanRuleParams{ID: id, HouseholdID: a.HouseholdID})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
