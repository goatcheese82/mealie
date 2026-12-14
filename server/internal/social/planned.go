package social

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/store"
)

// PlannedDays is how many days back the server looks for entries of the
// meal plan. A server that was off for a week writes the days it missed.
// Older days stay as they are, so a new server with an old meal plan does
// not fill the timeline.
const PlannedDays = 7

// plannedBatch is how many entries of the meal plan one transaction reads.
const plannedBatch = 500

// mealHours has the hour of the day that a timeline entry from the meal
// plan gets, so that the entries of one day are in the order of the meals.
var mealHours = map[string]int{
	"breakfast": 8, "lunch": 12, "snack": 15, "drink": 15, "dinner": 18, "side": 18, "dessert": 19,
}

// LogPlannedMeals writes a "made" entry on the timeline for each recipe
// of the meal plans whose day is over. The day of an entry ends at
// midnight in the zone. It returns how many timeline entries it wrote.
//
// A recipe gets one entry for a day and a household, also when the plan
// has it two times. It gets none when the household has a "made" entry
// for the recipe on that day already, because a person was faster. The
// server looks at each entry of the plan one time: when a person deletes
// the timeline entry, it does not come back.
func (s *Service) LogPlannedMeals(ctx context.Context, now time.Time, zone *time.Location) (int, error) {
	if zone == nil {
		zone = time.UTC
	}
	local := now.In(zone)
	// A day of the plan is a date without a zone. The database has it as
	// midnight UTC.
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	total := 0
	for {
		made, seen, err := s.logPlannedBatch(ctx, today, zone)
		total += made
		if err != nil || seen < plannedBatch {
			return total, err
		}
	}
}

func (s *Service) logPlannedBatch(ctx context.Context, today time.Time, zone *time.Location) (made, seen int, err error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, 0, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	q := s.q.WithTx(tx)
	rows, err := q.ListPlannedMealsToLog(ctx, store.ListPlannedMealsToLogParams{
		Since: today.AddDate(0, 0, -PlannedDays), Today: today, MaxRows: plannedBatch,
	})
	if err != nil {
		return 0, 0, fmt.Errorf("list the entries of the meal plan: %w", err)
	}
	if len(rows) == 0 {
		return 0, 0, nil
	}
	type made1 struct {
		household, recipe uuid.UUID
		day               time.Time
	}
	done := map[made1]bool{}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
		if r.RecipeID == nil {
			continue
		}
		key := made1{household: r.HouseholdID, recipe: *r.RecipeID, day: r.Day}
		if done[key] {
			continue
		}
		done[key] = true
		y, m, d := r.Day.Date()
		has, err := q.RecipeMadeBetween(ctx, store.RecipeMadeBetweenParams{
			RecipeID: *r.RecipeID, HouseholdID: r.HouseholdID,
			StartTime: time.Date(y, m, d, 0, 0, 0, 0, zone), EndTime: time.Date(y, m, d+1, 0, 0, 0, 0, zone),
		})
		if err != nil {
			return 0, 0, fmt.Errorf("look for a made entry: %w", err)
		}
		if has {
			continue
		}
		meal := r.EntryType
		if _, err := q.CreateRecipeEvent(ctx, store.CreateRecipeEventParams{
			GroupID: r.GroupID, RecipeID: *r.RecipeID, HouseholdID: r.HouseholdID, UserID: r.UserID,
			Kind: KindMade, Meal: &meal, HappenedAt: time.Date(y, m, d, mealHours[meal], 0, 0, 0, zone),
		}); err != nil {
			return 0, 0, fmt.Errorf("write a made entry: %w", err)
		}
		made++
	}
	if err := q.MarkPlannedMealsLogged(ctx, ids); err != nil {
		return 0, 0, fmt.Errorf("mark the entries of the meal plan: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, 0, fmt.Errorf("commit: %w", err)
	}
	return made, len(rows), nil
}
