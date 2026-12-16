package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/integrations"
	"github.com/goatcheese82/mealie/server/internal/planner"
	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// MealPlanEntryOut is one entry of the meal plan.
type MealPlanEntryOut struct {
	ID          uuid.UUID         `json:"id"`
	Day         string            `json:"day" format:"date" doc:"The day of the entry. For an entry with wholeWeek, the first day of its week."`
	WholeWeek   bool              `json:"wholeWeek" doc:"True for an entry that is for the 7 days that start on day, and not for one day"`
	EntryType   string            `json:"entryType" enum:"breakfast,lunch,dinner,side,snack,drink,dessert"`
	Position    int               `json:"position" doc:"The place in the list of its day, or of its week, from 0"`
	Title       string            `json:"title" doc:"Empty when the entry is a recipe and has no own title"`
	Note        string            `json:"note"`
	Recipe      *RecipeSummaryOut `json:"recipe,omitempty" doc:"Absent for an entry that has only a title"`
	RecipeScale float64           `json:"recipeScale" doc:"How many times the recipe is made: 2 is a double batch"`
	CreatedBy   *uuid.UUID        `json:"createdBy,omitempty" doc:"The person who added the entry. Absent when the account is deleted."`
	CreatedAt   time.Time         `json:"createdAt"`
	UpdatedAt   time.Time         `json:"updatedAt"`
}

// MealPlanEntriesOut is a list of entries.
type MealPlanEntriesOut struct {
	Items []MealPlanEntryOut `json:"items" nullable:"false"`
}

// MealPlanEntryBody is what a person writes for an entry.
type MealPlanEntryBody struct {
	Day         string     `json:"day" format:"date" doc:"The day, such as 2026-12-14. With wholeWeek, the first day of the week."`
	WholeWeek   bool       `json:"wholeWeek,omitempty" doc:"Make the entry for the 7 days that start on day, and not for one day"`
	EntryType   string     `json:"entryType" enum:"breakfast,lunch,dinner,side,snack,drink,dessert"`
	Title       string     `json:"title,omitempty" maxLength:"256" doc:"Necessary when there is no recipe"`
	Note        string     `json:"note,omitempty" maxLength:"2000"`
	RecipeID    *uuid.UUID `json:"recipeId,omitempty" doc:"A recipe of your group"`
	RecipeScale float64    `json:"recipeScale,omitempty" exclusiveMinimum:"0" maximum:"1000" doc:"1 when absent"`
}

// MealPlanRuleOut is a rule for the recipes that the planner picks at random.
type MealPlanRuleOut struct {
	ID        uuid.UUID `json:"id"`
	Weekday   string    `json:"weekday,omitempty" enum:"monday,tuesday,wednesday,thursday,friday,saturday,sunday" doc:"Absent for a rule for every day"`
	EntryType string    `json:"entryType,omitempty" enum:"breakfast,lunch,dinner,side,snack,drink,dessert" doc:"Absent for a rule for every meal"`
	Filter    string    `json:"filter" doc:"An expression in the filter language of the recipe list"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// MealPlanRulesOut is a list of rules.
type MealPlanRulesOut struct {
	Items []MealPlanRuleOut `json:"items" nullable:"false"`
}

// MealPlanRuleBody is what a person writes for a rule.
type MealPlanRuleBody struct {
	Weekday   string `json:"weekday,omitempty" enum:"monday,tuesday,wednesday,thursday,friday,saturday,sunday" doc:"Leave it out for every day"`
	EntryType string `json:"entryType,omitempty" enum:"breakfast,lunch,dinner,side,snack,drink,dessert" doc:"Leave it out for every meal"`
	Filter    string `json:"filter" minLength:"1" maxLength:"2000"`
}

func mealPlanEntryOut(e planner.Entry) MealPlanEntryOut {
	out := MealPlanEntryOut{
		ID: e.ID, Day: e.Day.Format(time.DateOnly), WholeWeek: e.WholeWeek(), EntryType: e.EntryType,
		Position: int(e.Position), Title: e.Title, Note: e.Note, RecipeScale: e.RecipeScale,
		CreatedBy: e.UserID, CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt,
	}
	if e.Recipe != nil {
		summary := recipeSummaryOut(*e.Recipe)
		out.Recipe = &summary
	}
	return out
}

func mealPlanRuleOut(r store.MealPlanRule) MealPlanRuleOut {
	out := MealPlanRuleOut{ID: r.ID, Filter: r.Filter, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
	if r.Weekday != nil {
		out.Weekday = *r.Weekday
	}
	if r.EntryType != nil {
		out.EntryType = *r.EntryType
	}
	return out
}

// planDay reads a day such as 2026-12-14.
func planDay(field, text string) (time.Time, error) {
	day, err := time.Parse(time.DateOnly, text)
	if err != nil {
		return time.Time{}, huma.Error422UnprocessableEntity(field + " must be a day such as 2026-12-14.")
	}
	return day, nil
}

func (b MealPlanEntryBody) input() (planner.EntryInput, error) {
	day, err := planDay("day", b.Day)
	if err != nil {
		return planner.EntryInput{}, err
	}
	return planner.EntryInput{
		Day: day, WholeWeek: b.WholeWeek, Type: planner.EntryType(b.EntryType),
		Title: b.Title, Note: b.Note, RecipeID: b.RecipeID, Scale: b.RecipeScale,
	}, nil
}

const mealPlanDoc = `The meal plan is for your household. Every person of the household can read and change it.

An entry is a recipe of your group, or only a title (for example "Leftovers"), for a meal on one day. With wholeWeek, the entry is for a week and not for a specific day: day is then the first day of the week, and the week is 7 days long.

Each day, and each week, is a list with an order. A new entry goes after the last entry of the same entryType. When the list has none, it goes before the first entry of a later type (the order is breakfast, lunch, dinner, side, snack, drink, dessert).`

const mealPlanRandomDoc = `Adds an entry with a recipe that the server picks at random from the recipes of your group.

The recipe fits every rule of your household for the weekday of the day and for the entryType. A rule without a weekday is for every day, and a rule without an entryType is for every meal. An entry with wholeWeek is not on one weekday, so only the rules for every day apply to it. Without rules, each recipe can be picked.

The answer is 409 when no recipe fits the rules.`

func (h *handlers) registerMealPlans(a huma.API) {
	tags := []string{"Meal plan"}
	errs := []int{http.StatusUnauthorized, http.StatusNotFound, http.StatusUnprocessableEntity}
	type entryOutput struct{ Body MealPlanEntryOut }
	type idInput struct {
		ID uuid.UUID `path:"id"`
	}

	huma.Register(a, huma.Operation{
		OperationID: "list-meal-plan-entries", Method: http.MethodGet, Path: "/api/v1/meal-plan/entries",
		Summary: "Entries of the meal plan", Description: mealPlanDoc + "\n\nThe answer has the entries of the days from `from` to `to`, and the entries of each week that has one of those days. The order is by day, then the entries for the week, then by position. The range can be 371 days.",
		Tags: tags, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, in *struct {
		From string `query:"from" format:"date" required:"true" doc:"The first day, such as 2026-12-14"`
		To   string `query:"to" format:"date" required:"true" doc:"The last day"`
	}) (*struct{ Body MealPlanEntriesOut }, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		from, err := planDay("from", in.From)
		if err != nil {
			return nil, err
		}
		to, err := planDay("to", in.To)
		if err != nil {
			return nil, err
		}
		entries, err := h.Planner.List(ctx, who, from, to)
		if err != nil {
			return nil, h.fail(ctx, "list meal plan entries", err)
		}
		out := &struct{ Body MealPlanEntriesOut }{Body: MealPlanEntriesOut{Items: make([]MealPlanEntryOut, 0, len(entries))}}
		for _, e := range entries {
			out.Body.Items = append(out.Body.Items, mealPlanEntryOut(e))
		}
		return out, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "create-meal-plan-entry", Method: http.MethodPost, Path: "/api/v1/meal-plan/entries",
		Summary: "Add an entry to the meal plan", Description: mealPlanDoc,
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusCreated, Errors: errs,
	}, func(ctx context.Context, in *struct{ Body MealPlanEntryBody }) (*entryOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		data, err := in.Body.input()
		if err != nil {
			return nil, err
		}
		entry, err := h.Planner.Create(ctx, who, data)
		if err != nil {
			return nil, h.fail(ctx, "create meal plan entry", err)
		}
		h.emit(ctx, integrations.MealPlanCreated, mealName(entry), "/planner")
		return &entryOutput{Body: mealPlanEntryOut(entry)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "create-random-meal-plan-entry", Method: http.MethodPost, Path: "/api/v1/meal-plan/entries/random",
		Summary: "Add an entry with a recipe that the server picks", Description: mealPlanRandomDoc,
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusCreated,
		Errors: append([]int{http.StatusConflict}, errs...),
	}, func(ctx context.Context, in *struct {
		Body struct {
			Day       string `json:"day" format:"date"`
			WholeWeek bool   `json:"wholeWeek,omitempty"`
			EntryType string `json:"entryType" enum:"breakfast,lunch,dinner,side,snack,drink,dessert"`
		}
	}) (*entryOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		day, err := planDay("day", in.Body.Day)
		if err != nil {
			return nil, err
		}
		entry, err := h.Planner.Random(ctx, who, day, in.Body.WholeWeek, planner.EntryType(in.Body.EntryType))
		if err != nil {
			return nil, h.fail(ctx, "create random meal plan entry", err)
		}
		h.emit(ctx, integrations.MealPlanCreated, mealName(entry), "/planner")
		return &entryOutput{Body: mealPlanEntryOut(entry)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "get-meal-plan-entry", Method: http.MethodGet, Path: "/api/v1/meal-plan/entries/{id}",
		Summary: "One entry of the meal plan", Tags: tags, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, in *idInput) (*entryOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		entry, err := h.Planner.Get(ctx, who, in.ID)
		if err != nil {
			return nil, h.fail(ctx, "get meal plan entry", err)
		}
		return &entryOutput{Body: mealPlanEntryOut(entry)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "update-meal-plan-entry", Method: http.MethodPut, Path: "/api/v1/meal-plan/entries/{id}",
		Summary:     "Change an entry of the meal plan",
		Description: "Send the whole entry. An entry that goes to another day, or between a day and its week, gets a place in the new list as a new entry does. If not, it keeps its place.",
		Tags:        tags, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, in *struct {
		ID   uuid.UUID `path:"id"`
		Body MealPlanEntryBody
	}) (*entryOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		data, err := in.Body.input()
		if err != nil {
			return nil, err
		}
		entry, err := h.Planner.Update(ctx, who, in.ID, data)
		if err != nil {
			return nil, h.fail(ctx, "update meal plan entry", err)
		}
		h.emit(ctx, integrations.MealPlanUpdated, mealName(entry), "/planner")
		return &entryOutput{Body: mealPlanEntryOut(entry)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "delete-meal-plan-entry", Method: http.MethodDelete, Path: "/api/v1/meal-plan/entries/{id}",
		Summary: "Remove an entry from the meal plan", Tags: tags, Security: signedIn,
		DefaultStatus: http.StatusNoContent, Errors: errs,
	}, func(ctx context.Context, in *idInput) (*struct{}, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		old, err := h.Planner.Get(ctx, who, in.ID)
		if err != nil {
			return nil, h.fail(ctx, "delete meal plan entry", err)
		}
		if err := h.Planner.Delete(ctx, who, in.ID); err != nil {
			return nil, h.fail(ctx, "delete meal plan entry", err)
		}
		h.emit(ctx, integrations.MealPlanDeleted, mealName(old), "/planner")
		return nil, nil
	})

	type listOrder struct {
		Day       string      `json:"day" format:"date"`
		WholeWeek bool        `json:"wholeWeek,omitempty" doc:"True for the list of the week that starts on day"`
		EntryIDs  []uuid.UUID `json:"entryIds" maxItems:"200" nullable:"false" doc:"The entries of the list, in their new order. An empty list is correct for a list that loses all its entries."`
	}
	huma.Register(a, huma.Operation{
		OperationID: "order-meal-plan", Method: http.MethodPut, Path: "/api/v1/meal-plan/order",
		Summary:     "Put lists of the meal plan in a new order",
		Description: "Send each list that changes: a day, or the week that starts on a day, with the ids of its entries in the new order. To move an entry from one list to another, send both lists.\n\nThe ids must be exactly the entries that the lists have now. If another person changed one of the lists in the meantime, the answer is 409 and nothing moves: load the plan again.",
		Tags:        tags, Security: signedIn, DefaultStatus: http.StatusNoContent,
		Errors: append([]int{http.StatusConflict}, errs...),
	}, func(ctx context.Context, in *struct {
		Body struct {
			Lists []listOrder `json:"lists" minItems:"1" maxItems:"60" nullable:"false"`
		}
	}) (*struct{}, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		lists := make([]planner.ListOrder, len(in.Body.Lists))
		for i, l := range in.Body.Lists {
			day, err := planDay("day", l.Day)
			if err != nil {
				return nil, err
			}
			lists[i] = planner.ListOrder{Day: day, WholeWeek: l.WholeWeek, EntryIDs: l.EntryIDs}
		}
		if err := h.Planner.Reorder(ctx, who, lists); err != nil {
			return nil, h.fail(ctx, "order meal plan", err)
		}
		return nil, nil
	})

	type ruleOutput struct{ Body MealPlanRuleOut }
	ruleInput := func(b MealPlanRuleBody) planner.RuleInput {
		return planner.RuleInput{Weekday: b.Weekday, Type: planner.EntryType(b.EntryType), Filter: b.Filter}
	}
	ruleDoc := "A rule limits the recipes that the server picks for a random entry. See POST /api/v1/meal-plan/entries/random. " +
		"The filter is an expression in the filter language of the recipe list. Fields: " + strings.Join(recipes.Fields.Fields(), ", ") + ". " +
		"A household can have 100 rules."

	huma.Register(a, huma.Operation{
		OperationID: "list-meal-plan-rules", Method: http.MethodGet, Path: "/api/v1/meal-plan/rules",
		Summary: "Rules of the meal plan", Description: ruleDoc, Tags: tags, Security: signedIn, Errors: []int{http.StatusUnauthorized},
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body MealPlanRulesOut }, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		rules, err := h.Planner.Rules(ctx, who)
		if err != nil {
			return nil, h.fail(ctx, "list meal plan rules", err)
		}
		out := &struct{ Body MealPlanRulesOut }{Body: MealPlanRulesOut{Items: make([]MealPlanRuleOut, 0, len(rules))}}
		for _, r := range rules {
			out.Body.Items = append(out.Body.Items, mealPlanRuleOut(r))
		}
		return out, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "create-meal-plan-rule", Method: http.MethodPost, Path: "/api/v1/meal-plan/rules",
		Summary: "Add a rule to the meal plan", Description: ruleDoc, Tags: tags, Security: signedIn,
		DefaultStatus: http.StatusCreated, Errors: append([]int{http.StatusConflict}, errs...),
	}, func(ctx context.Context, in *struct{ Body MealPlanRuleBody }) (*ruleOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		rule, err := h.Planner.CreateRule(ctx, who, ruleInput(in.Body))
		if err != nil {
			return nil, h.fail(ctx, "create meal plan rule", err)
		}
		return &ruleOutput{Body: mealPlanRuleOut(rule)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "get-meal-plan-rule", Method: http.MethodGet, Path: "/api/v1/meal-plan/rules/{id}",
		Summary: "One rule of the meal plan", Tags: tags, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, in *idInput) (*ruleOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		rule, err := h.Planner.Rule(ctx, who, in.ID)
		if err != nil {
			return nil, h.fail(ctx, "get meal plan rule", err)
		}
		return &ruleOutput{Body: mealPlanRuleOut(rule)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "update-meal-plan-rule", Method: http.MethodPut, Path: "/api/v1/meal-plan/rules/{id}",
		Summary: "Change a rule of the meal plan", Description: ruleDoc, Tags: tags, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, in *struct {
		ID   uuid.UUID `path:"id"`
		Body MealPlanRuleBody
	}) (*ruleOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		rule, err := h.Planner.UpdateRule(ctx, who, in.ID, ruleInput(in.Body))
		if err != nil {
			return nil, h.fail(ctx, "update meal plan rule", err)
		}
		return &ruleOutput{Body: mealPlanRuleOut(rule)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "delete-meal-plan-rule", Method: http.MethodDelete, Path: "/api/v1/meal-plan/rules/{id}",
		Summary: "Remove a rule from the meal plan", Tags: tags, Security: signedIn,
		DefaultStatus: http.StatusNoContent, Errors: errs,
	}, func(ctx context.Context, in *idInput) (*struct{}, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		if err := h.Planner.DeleteRule(ctx, who, in.ID); err != nil {
			return nil, h.fail(ctx, "delete meal plan rule", err)
		}
		return nil, nil
	})
}
