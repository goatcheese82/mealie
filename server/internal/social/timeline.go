package social

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/goatcheese82/mealie/server/internal/planner"
	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// The kinds of timeline entries.
const (
	// KindMade says that a household made the recipe.
	KindMade = "made"
	// KindNote is free text.
	KindNote = "note"
	// KindCreated says that the recipe was added. It is not in the
	// database: it comes from the recipe, and nobody can change it.
	KindCreated = "created"
)

// Kinds are all kinds, for the filter of the timeline.
var Kinds = []string{KindMade, KindNote, KindCreated}

// Limits of a timeline page.
const (
	DefaultPage = 30
	MaxPage     = 100
)

// Event is an entry of the timeline.
type Event struct {
	// ID is the id of the recipe for a 'created' entry.
	ID          uuid.UUID
	RecipeID    uuid.UUID
	HouseholdID uuid.UUID
	// UserID is nil when the account is deleted.
	UserID        *uuid.UUID
	UserName      string
	HouseholdName string
	Kind          string
	// Meal is the meal that the recipe was made for, or empty.
	Meal       string
	Message    string
	HappenedAt time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// CanEdit reports whether the actor can change or delete the entry: the
// people of its household and an admin can. Nobody can change a 'created'
// entry.
func (e Event) CanEdit(a recipes.Actor) bool {
	return e.Kind != KindCreated && (a.Admin || e.HouseholdID == a.HouseholdID)
}

// EventInput is what a person writes for a timeline entry.
type EventInput struct {
	// Kind is KindMade or KindNote. A change of an entry does not use it.
	Kind string
	// Meal is for a 'made' entry, and can be empty.
	Meal string
	// Message is necessary for a note.
	Message string
	// HappenedAt is the time of the entry. Zero is now.
	HappenedAt time.Time
}

// clean checks the input for an entry of this kind.
func (in *EventInput) clean(kind string, now time.Time) error {
	var err error
	if in.Message, err = text(in.Message, MaxMessage); err != nil {
		return err
	}
	switch kind {
	case KindMade:
		if in.Meal != "" && !slices.Contains(planner.EntryTypes, planner.EntryType(in.Meal)) {
			return ErrBadMeal
		}
	case KindNote:
		if in.Meal != "" {
			return ErrBadMeal
		}
		if in.Message == "" {
			return ErrNoText
		}
	default:
		return ErrBadKind
	}
	if in.HappenedAt.IsZero() {
		in.HappenedAt = now
	}
	// A day of room, because the clock of the person can be in another
	// time zone than the clock of the server.
	if in.HappenedAt.After(now.Add(24*time.Hour)) || in.HappenedAt.Year() < 1900 {
		return ErrBadTime
	}
	return nil
}

func (in EventInput) meal() *string {
	if in.Meal == "" {
		return nil
	}
	return &in.Meal
}

// TimelineQuery selects one page of the timeline of the group.
type TimelineQuery struct {
	// RecipeID limits the timeline to one recipe.
	RecipeID *uuid.UUID
	// HouseholdID limits the timeline to the entries of one household.
	HouseholdID *uuid.UUID
	// Kinds limits the timeline to some kinds. Empty is all kinds.
	Kinds  []string
	Limit  int
	Cursor string
}

// TimelinePage is one page of the timeline, newest first.
type TimelinePage struct {
	Items []Event
	// NextCursor is empty on the last page.
	NextCursor string
}

// timelineCursor is the place of the last entry of a page.
type timelineCursor struct {
	Time time.Time `json:"t"`
	ID   uuid.UUID `json:"i"`
}

func eventOf(r store.GetRecipeEventRow) Event {
	e := Event{
		ID: r.ID, RecipeID: r.RecipeID, HouseholdID: r.HouseholdID, UserID: r.UserID,
		UserName: r.UserName, HouseholdName: r.HouseholdName, Kind: r.Kind, Message: r.Message,
		HappenedAt: r.HappenedAt, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
	if r.Meal != nil {
		e.Meal = *r.Meal
	}
	return e
}

// Timeline gives one page of the timeline of the group, newest first.
func (s *Service) Timeline(ctx context.Context, a recipes.Actor, tq TimelineQuery) (TimelinePage, error) {
	if tq.Limit <= 0 {
		tq.Limit = DefaultPage
	}
	tq.Limit = min(tq.Limit, MaxPage)
	for _, k := range tq.Kinds {
		if !slices.Contains(Kinds, k) {
			return TimelinePage{}, ErrBadKind
		}
	}
	args := store.ListTimelineParams{
		GroupID: a.GroupID, RecipeID: tq.RecipeID, HouseholdID: tq.HouseholdID,
		Count: int32(tq.Limit) + 1,
	}
	if len(tq.Kinds) > 0 {
		args.Kinds = tq.Kinds
	}
	if tq.Cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(tq.Cursor)
		if err != nil {
			return TimelinePage{}, ErrBadCursor
		}
		var after timelineCursor
		if err := json.Unmarshal(raw, &after); err != nil || after.Time.IsZero() {
			return TimelinePage{}, ErrBadCursor
		}
		args.BeforeTime, args.BeforeID = &after.Time, after.ID
	}
	if tq.RecipeID != nil {
		if err := s.recipe(ctx, a, *tq.RecipeID); err != nil {
			return TimelinePage{}, err
		}
	}
	rows, err := s.q.ListTimeline(ctx, args)
	if err != nil {
		return TimelinePage{}, err
	}
	page := TimelinePage{Items: make([]Event, 0, len(rows))}
	if len(rows) > tq.Limit {
		rows = rows[:tq.Limit]
		last := rows[len(rows)-1]
		raw, err := json.Marshal(timelineCursor{Time: last.HappenedAt, ID: last.ID})
		if err != nil {
			return TimelinePage{}, err
		}
		page.NextCursor = base64.RawURLEncoding.EncodeToString(raw)
	}
	for _, r := range rows {
		page.Items = append(page.Items, eventOf(store.GetRecipeEventRow{
			ID: r.ID, GroupID: a.GroupID, RecipeID: r.RecipeID, HouseholdID: r.HouseholdID, UserID: r.UserID,
			Kind: r.Kind, Meal: r.Meal, Message: r.Message, HappenedAt: r.HappenedAt,
			CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, UserName: r.UserName, HouseholdName: r.HouseholdName,
		}))
	}
	return page, nil
}

func (s *Service) event(ctx context.Context, a recipes.Actor, id uuid.UUID) (Event, error) {
	r, err := s.q.GetRecipeEvent(ctx, store.GetRecipeEventParams{ID: id, GroupID: a.GroupID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Event{}, ErrNotFound
	}
	if err != nil {
		return Event{}, err
	}
	return eventOf(r), nil
}

// AddEvent writes a timeline entry of the household of the actor for a
// recipe. A 'made' entry also moves the "last made" of the recipe.
func (s *Service) AddEvent(ctx context.Context, a recipes.Actor, recipeID uuid.UUID, in EventInput) (Event, error) {
	if err := in.clean(in.Kind, time.Now()); err != nil {
		return Event{}, err
	}
	if err := s.recipe(ctx, a, recipeID); err != nil {
		return Event{}, err
	}
	n, err := s.q.CountRecipeEvents(ctx, store.CountRecipeEventsParams{RecipeID: recipeID, HouseholdID: a.HouseholdID})
	if err != nil {
		return Event{}, err
	}
	if n >= MaxEvents {
		return Event{}, ErrTooMany
	}
	id, err := s.q.CreateRecipeEvent(ctx, store.CreateRecipeEventParams{
		GroupID: a.GroupID, RecipeID: recipeID, HouseholdID: a.HouseholdID, UserID: &a.UserID,
		Kind: in.Kind, Meal: in.meal(), Message: in.Message, HappenedAt: in.HappenedAt,
	})
	if err != nil {
		return Event{}, gone(err)
	}
	return s.event(ctx, a, id)
}

// EditEvent changes the meal, the text and the time of a timeline entry.
// The kind stays.
func (s *Service) EditEvent(ctx context.Context, a recipes.Actor, id uuid.UUID, in EventInput) (Event, error) {
	e, err := s.event(ctx, a, id)
	if err != nil {
		return Event{}, err
	}
	if !e.CanEdit(a) {
		return Event{}, ErrForbidden
	}
	if in.HappenedAt.IsZero() {
		in.HappenedAt = e.HappenedAt
	}
	if err := in.clean(e.Kind, time.Now()); err != nil {
		return Event{}, err
	}
	n, err := s.q.UpdateRecipeEvent(ctx, store.UpdateRecipeEventParams{
		ID: id, Meal: in.meal(), Message: in.Message, HappenedAt: in.HappenedAt,
	})
	if err != nil {
		return Event{}, err
	}
	if n == 0 {
		return Event{}, ErrNotFound
	}
	return s.event(ctx, a, id)
}

// RemoveEvent deletes a timeline entry. For a 'made' entry, the "last
// made" of the recipe goes back to the entry before it.
func (s *Service) RemoveEvent(ctx context.Context, a recipes.Actor, id uuid.UUID) error {
	e, err := s.event(ctx, a, id)
	if err != nil {
		return err
	}
	if !e.CanEdit(a) {
		return ErrForbidden
	}
	n, err := s.q.DeleteRecipeEvent(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
