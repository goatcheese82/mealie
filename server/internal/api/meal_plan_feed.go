package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/goatcheese82/mealie/server/internal/planner"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// FeedPath is the start of the path of each calendar feed. The part after
// it is the secret token of a household.
const FeedPath = "/api/v1/meal-plan/feeds/"

// MealPlanFeedOut is the calendar feed of a household.
type MealPlanFeedOut struct {
	Enabled   bool       `json:"enabled" doc:"False when your household has no feed"`
	URL       string     `json:"url,omitempty" doc:"The address for a calendar app. It is a secret: each person who has it can read the meal plan."`
	CreatedAt *time.Time `json:"createdAt,omitempty" doc:"When the address was made"`
}

func (h *handlers) mealPlanFeedOut(f *store.MealPlanFeed) MealPlanFeedOut {
	if f == nil {
		return MealPlanFeedOut{}
	}
	return MealPlanFeedOut{Enabled: true, URL: h.BaseURL + FeedPath + f.Token + "/meal-plan.ics", CreatedAt: &f.CreatedAt}
}

const mealPlanFeedDoc = `The calendar feed gives the meal plan of your household to a calendar app, as an iCalendar file that the app reads again from time to time.

A calendar app cannot sign in. So the address of the feed has a secret token, and each person who has the address can read the plan. Every person of your household can read the address. A person who can manage the household can make a new address, which stops the old one, and can turn the feed off.`

const mealPlanFeedFileDoc = `The meal plan of a household as an iCalendar file, for a calendar app. No sign-in is necessary: the token in the address is the secret. The answer is 404 when no feed has the token.

The file has the entries from 90 days before today, and all later entries. Each entry is an event. An event is for the whole day, unless the address gives a time for its meal: ` + "`dinner=18:30`" + ` makes each dinner an event at 18:30 in the time zone ` + "`tz`" + `, with the length ` + "`length`" + `. An entry for a week is always an event for the 7 whole days.

` + "`summary` and `description`" + ` are the texts of an event. They can use fields of the entry in the form ${field}. A field that an entry does not have is empty. The fields are: `

func (h *handlers) registerMealPlanFeed(a huma.API) {
	tags := []string{"Meal plan"}
	type feedOutput struct{ Body MealPlanFeedOut }

	huma.Register(a, huma.Operation{
		OperationID: "get-meal-plan-feed", Method: http.MethodGet, Path: "/api/v1/meal-plan/feed",
		Summary: "The calendar feed of your household", Description: mealPlanFeedDoc,
		Tags: tags, Security: signedIn, Errors: []int{http.StatusUnauthorized},
	}, func(ctx context.Context, _ *struct{}) (*feedOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		feed, err := h.Planner.Feed(ctx, who)
		if err != nil {
			return nil, h.fail(ctx, "get meal plan feed", err)
		}
		return &feedOutput{Body: h.mealPlanFeedOut(feed)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "new-meal-plan-feed", Method: http.MethodPut, Path: "/api/v1/meal-plan/feed",
		Summary:     "Turn the calendar feed on, or make a new address for it",
		Description: mealPlanFeedDoc + "\n\nEach call makes a new address. The address from before stops working, so each calendar app needs the new one.",
		Tags:        tags, Security: signedIn, Errors: []int{http.StatusUnauthorized, http.StatusForbidden},
	}, func(ctx context.Context, _ *struct{}) (*feedOutput, error) {
		if _, err := signedInWith(ctx, canManageHousehold); err != nil {
			return nil, err
		}
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		feed, err := h.Planner.NewFeed(ctx, who)
		if err != nil {
			return nil, h.fail(ctx, "new meal plan feed", err)
		}
		return &feedOutput{Body: h.mealPlanFeedOut(&feed)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "delete-meal-plan-feed", Method: http.MethodDelete, Path: "/api/v1/meal-plan/feed",
		Summary:     "Turn the calendar feed off",
		Description: "The address of the feed stops working. The answer is 204 also when the feed was off.",
		Tags:        tags, Security: signedIn, DefaultStatus: http.StatusNoContent,
		Errors: []int{http.StatusUnauthorized, http.StatusForbidden},
	}, func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		if _, err := signedInWith(ctx, canManageHousehold); err != nil {
			return nil, err
		}
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		if err := h.Planner.DeleteFeed(ctx, who); err != nil {
			return nil, h.fail(ctx, "delete meal plan feed", err)
		}
		return nil, nil
	})

	type fileInput struct {
		Token       string   `path:"token" minLength:"32" maxLength:"128" doc:"The secret token of the feed"`
		IfNoneMatch string   `header:"If-None-Match"`
		Types       []string `query:"types" enum:"breakfast,lunch,dinner,side,snack,drink,dessert" doc:"Only these meals, with commas between them. Leave out for all meals."`
		RecipesOnly bool     `query:"recipesOnly" doc:"Leave out the entries that have only a title"`
		TZ          string   `query:"tz" maxLength:"64" example:"Europe/Berlin" doc:"The IANA time zone of the times of the meals. UTC when absent."`
		Length      int      `query:"length" minimum:"1" maximum:"1440" doc:"The length in minutes of an event that has a time. 60 when absent."`
		Summary     string   `query:"summary" maxLength:"500" doc:"The title of an event. ${type}: ${title} when absent."`
		Description string   `query:"description" maxLength:"500" doc:"The description of an event. The note and the address of the recipe when absent."`
		Breakfast   string   `query:"breakfast" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$" example:"08:00" doc:"The time of each breakfast. A whole-day event when absent."`
		Lunch       string   `query:"lunch" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$" doc:"The time of each lunch"`
		Dinner      string   `query:"dinner" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$" doc:"The time of each dinner"`
		Side        string   `query:"side" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$" doc:"The time of each side"`
		Snack       string   `query:"snack" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$" doc:"The time of each snack"`
		Drink       string   `query:"drink" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$" doc:"The time of each drink"`
		Dessert     string   `query:"dessert" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$" doc:"The time of each dessert"`
	}
	huma.Register(a, huma.Operation{
		OperationID: "get-meal-plan-feed-file", Method: http.MethodGet, Path: FeedPath + "{token}/meal-plan.ics",
		Summary:     "The meal plan as a calendar file",
		Description: mealPlanFeedFileDoc + strings.Join(planner.FeedFields, ", ") + ".",
		Tags:        tags, Errors: []int{http.StatusNotFound, http.StatusUnprocessableEntity},
		Responses: binary("The calendar file", "text/calendar"),
	}, func(ctx context.Context, in *fileInput) (*huma.StreamResponse, error) {
		opt := planner.FeedOptions{
			NoTitles: in.RecipesOnly, Length: time.Duration(in.Length) * time.Minute,
			Summary: in.Summary, Description: in.Description, Times: map[planner.EntryType]planner.Clock{},
		}
		for _, t := range in.Types {
			opt.Types = append(opt.Types, planner.EntryType(t))
		}
		if in.TZ != "" {
			// "Local" is the zone of the server, which the address must not depend on.
			zone, err := time.LoadLocation(in.TZ)
			if err != nil || in.TZ == "Local" {
				return nil, huma.Error422UnprocessableEntity("tz: this is not a time zone that the server knows. An example is Europe/Berlin.")
			}
			opt.Zone = zone
		}
		for t, text := range map[planner.EntryType]string{
			planner.Breakfast: in.Breakfast, planner.Lunch: in.Lunch, planner.Dinner: in.Dinner, planner.Side: in.Side,
			planner.Snack: in.Snack, planner.Drink: in.Drink, planner.Dessert: in.Dessert,
		} {
			if at, ok := planner.ParseClock(text); ok {
				opt.Times[t] = at
			}
		}
		now := time.Now().UTC()
		file, err := h.Planner.Calendar(ctx, in.Token, opt, h.BaseURL, planner.Day(now.Date()))
		if err != nil {
			return nil, h.fail(ctx, "get meal plan feed file", err)
		}
		sum := sha256.Sum256(file)
		etag := `"` + hex.EncodeToString(sum[:16]) + `"`
		return &huma.StreamResponse{Body: func(hctx huma.Context) {
			hctx.SetHeader("ETag", etag)
			// The address is a secret, so no shared cache keeps the file. The
			// app asks each time, and gets 304 when nothing changed.
			hctx.SetHeader("Cache-Control", "private, no-cache")
			hctx.SetHeader("X-Robots-Tag", "noindex")
			if strings.Contains(in.IfNoneMatch, etag) {
				hctx.SetStatus(http.StatusNotModified)
				return
			}
			hctx.SetHeader("Content-Type", "text/calendar; charset=utf-8")
			hctx.SetHeader("Content-Disposition", `inline; filename="meal-plan.ics"`)
			hctx.SetHeader("X-Content-Type-Options", "nosniff")
			_, _ = hctx.BodyWriter().Write(file)
		}}, nil
	})
}
