package planner

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/goatcheese82/mealie/server/internal/auth"
	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/store"
)

type recipeRef = recipes.Ref

// farDay is later than each day of a plan.
var farDay = Day(9999, time.December, 31)

// Feed returns the calendar feed of the household, or nil when the
// household has no feed.
func (s *Service) Feed(ctx context.Context, a recipes.Actor) (*store.MealPlanFeed, error) {
	feed, err := s.q.GetMealPlanFeed(ctx, a.HouseholdID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &feed, nil
}

// NewFeed turns the feed of the household on, with a new token. An
// address with an older token stops working.
func (s *Service) NewFeed(ctx context.Context, a recipes.Actor) (store.MealPlanFeed, error) {
	return s.q.SetMealPlanFeed(ctx, store.SetMealPlanFeedParams{
		HouseholdID: a.HouseholdID, GroupID: a.GroupID, Token: auth.NewToken(), UserID: &a.UserID,
	})
}

// DeleteFeed turns the feed of the household off.
func (s *Service) DeleteFeed(ctx context.Context, a recipes.Actor) error {
	_, err := s.q.DeleteMealPlanFeed(ctx, a.HouseholdID)
	return err
}

// Calendar returns the iCalendar file of the feed with the token: the
// plan from FeedPastDays days before today. The error is ErrNotFound when
// no feed has the token.
func (s *Service) Calendar(ctx context.Context, token string, opt FeedOptions, baseURL string, today time.Time) ([]byte, error) {
	feed, err := s.q.GetMealPlanFeedByToken(ctx, token)
	if err != nil {
		return nil, mapErr(err)
	}
	rows, err := s.q.ListMealPlanEntries(ctx, store.ListMealPlanEntriesParams{
		HouseholdID: feed.HouseholdID, FromDay: today.AddDate(0, 0, -FeedPastDays), ToDay: farDay, MaxRows: MaxEntries,
	})
	if err != nil {
		return nil, err
	}
	// The feed reads as the household: it has no person.
	entries, err := s.withRecipes(ctx, recipes.Actor{GroupID: feed.GroupID, HouseholdID: feed.HouseholdID}, rows)
	if err != nil {
		return nil, err
	}
	return calendar(entries, opt, "Mealie - "+feed.HouseholdName, baseURL), nil
}
