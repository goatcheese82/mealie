package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/recipes"
)

// FoodRefOut names a food.
type FoodRefOut struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	PluralName string    `json:"pluralName"`
}

// SubstitutedFoodOut is a food of a recipe that you do not have, with the
// substitute that you have.
type SubstitutedFoodOut struct {
	Food       FoodRefOut `json:"food" doc:"The food of the recipe"`
	Substitute FoodRefOut `json:"substitute" doc:"The food to use instead"`
}

// RecipeSuggestionOut is a recipe that fits what you have.
type RecipeSuggestionOut struct {
	Recipe           RecipeSummaryOut     `json:"recipe"`
	MissingFoods     []FoodRefOut         `json:"missingFoods" nullable:"false" doc:"Foods of the recipe that you do not have and cannot substitute"`
	SubstitutedFoods []SubstitutedFoodOut `json:"substitutedFoods" nullable:"false" doc:"Foods of the recipe that you do not have, each with a substitute that you have"`
	MissingTools     []OrganizerRefOut    `json:"missingTools" nullable:"false" doc:"Tools of the recipe that you do not have. Empty when the request has no toolIds."`
}

// RecipeSuggestionsOut is the answer of the recipe finder.
type RecipeSuggestionsOut struct {
	Items []RecipeSuggestionOut `json:"items" nullable:"false" doc:"The best fit first"`
}

const suggestionsDoc = `Finds recipes of your group that you can make with the foods and the tools that you have.

**Foods.** Send the foods that you have in foodIds. With includeFoodsOnHand, the foods that your household has on hand count too. A recipe is in the answer when it uses one or more of the foods in foodIds, and it needs at most maxMissingFoods foods that you do not have. A request without foodIds and without toolIds uses the foods on hand as foodIds.

**Substitutions.** With includeSubstitutions, a food that you do not have is not missing when you have one of its substitutes. A substitution of the ingredient line in the recipe comes before a substitution of the food.

**Tools.** With toolIds, a recipe can need at most maxMissingTools tools that are not in toolIds. With includeToolsOnHand, the tools of your household count too. A request without toolIds does not look at tools.

The order is: fewest missing tools, fewest missing foods, most foods of foodIds used, name. An ingredient line without a food is not counted.`

// suggestionsOut is the answer of the finder for the suggestions.
func suggestionsOut(found []recipes.Suggestion) RecipeSuggestionsOut {
	out := RecipeSuggestionsOut{Items: make([]RecipeSuggestionOut, 0, len(found))}
	for _, s := range found {
		item := RecipeSuggestionOut{
			Recipe:       recipeSummaryOut(s.Recipe),
			MissingFoods: make([]FoodRefOut, 0, len(s.MissingFoods)), SubstitutedFoods: make([]SubstitutedFoodOut, 0, len(s.SubstitutedFoods)),
			MissingTools: refsOut(s.MissingTools),
		}
		for _, f := range s.MissingFoods {
			item.MissingFoods = append(item.MissingFoods, FoodRefOut(f))
		}
		for _, swap := range s.SubstitutedFoods {
			item.SubstitutedFoods = append(item.SubstitutedFoods, SubstitutedFoodOut{Food: FoodRefOut(swap.Food), Substitute: FoodRefOut(swap.Substitute)})
		}
		out.Items = append(out.Items, item)
	}
	return out
}

func (h *handlers) registerRecipeSuggestions(a huma.API) {
	type input struct {
		FoodIDs              []uuid.UUID `query:"foodIds,explode" maxItems:"100" doc:"Foods that you have. Repeat the parameter for each food."`
		ToolIDs              []uuid.UUID `query:"toolIds,explode" maxItems:"100" doc:"Tools that you have. Repeat the parameter for each tool."`
		IncludeFoodsOnHand   bool        `query:"includeFoodsOnHand" default:"true" doc:"Count the foods that your household has on hand"`
		IncludeToolsOnHand   bool        `query:"includeToolsOnHand" default:"true" doc:"Count the tools that your household has"`
		IncludeSubstitutions bool        `query:"includeSubstitutions" default:"true"`
		MaxMissingFoods      int         `query:"maxMissingFoods" minimum:"0" maximum:"100" default:"5"`
		MaxMissingTools      int         `query:"maxMissingTools" minimum:"0" maximum:"100" default:"5"`
		Filter               string      `query:"filter" maxLength:"2000"`
		Limit                int         `query:"limit" minimum:"1" maximum:"100" default:"20"`
	}
	type output struct{ Body RecipeSuggestionsOut }

	const path = "/api/v1/recipes/suggestions"
	huma.Register(a, huma.Operation{
		OperationID: "suggest-recipes", Method: http.MethodGet, Path: path,
		Summary: "Find recipes for what you have", Description: suggestionsDoc,
		Tags: []string{"Recipes"}, Security: signedIn, Errors: []int{http.StatusUnauthorized, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *input) (*output, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		found, err := h.Recipes.Suggest(ctx, who, recipes.SuggestQuery{
			FoodIDs: in.FoodIDs, ToolIDs: in.ToolIDs, FoodsOnHand: in.IncludeFoodsOnHand, ToolsOnHand: in.IncludeToolsOnHand,
			Substitutions: in.IncludeSubstitutions, MaxMissingFoods: in.MaxMissingFoods, MaxMissingTools: in.MaxMissingTools,
			Filter: in.Filter, Limit: in.Limit,
		})
		if err != nil {
			return nil, h.fail(ctx, "suggest recipes", err)
		}
		return &output{Body: suggestionsOut(found)}, nil
	})
	// The filter's field list comes from the code, so the docs cannot go stale.
	for _, param := range a.OpenAPI().Paths[path].Get.Parameters {
		if param.Name == "filter" {
			param.Description = recipeFilterDoc + strings.Join(recipes.Fields.Fields(), ", ") + "."
		}
	}
}
