package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/goatcheese82/mealie/server/internal/ingredient"
	"github.com/goatcheese82/mealie/server/internal/recipes"
)

// ParsedIngredientOut is one ingredient line, read into its parts.
type ParsedIngredientOut struct {
	Input          string             `json:"input" doc:"The line as you sent it"`
	Quantity       *float64           `json:"quantity,omitempty" doc:"Absent when the line has no quantity. For a range such as 2-3, the smaller number."`
	Unit           *IngredientUnitOut `json:"unit,omitempty" doc:"The unit of your group. Absent when the line has no unit, or your group does not have the unit."`
	UnitText       string             `json:"unitText" doc:"The unit as the line writes it. Empty when the line has no unit."`
	UnitName       string             `json:"unitName" doc:"A name for the unit, in the singular. Use it to make the unit when unit is absent."`
	UnitPluralName string             `json:"unitPluralName" doc:"The plural of unitName, when unit is absent and the reader knows the plural. If not, it is empty."`
	Food           *IngredientFoodOut `json:"food,omitempty" doc:"The food of your group. Absent when your group does not have the food."`
	FoodText       string             `json:"foodText" doc:"The name of the food as the line writes it"`
	Note           string             `json:"note" doc:"The rest of the line: how to prepare the food, sizes and alternatives"`
}

// ParsedIngredientsOut is the answer of the ingredient parser.
type ParsedIngredientsOut struct {
	Items []ParsedIngredientOut `json:"items" nullable:"false" doc:"One item for each line, in the same order"`
}

const parseIngredientsDoc = `Reads ingredient lines such as "2 cups flour, sifted" into a quantity, a unit, a food and a note. It saves nothing.

The reader works with rules. It knows whole numbers, decimal numbers, fractions (1/2, ½, 1 1/2), ranges (2-3) and the English words for one to twelve. It finds a unit when the word is a name, an abbreviation or an alias of a unit of your group, or a common English unit. It compares the name of the food with the names, plural names and aliases of the foods of your group, and it accepts a small spelling difference.

When your group does not have the unit or the food, unit or food is absent, and unitText or foodText has the text. Words that say how the food is, such as "large" or "chopped", go to the note when the rest is a food of your group.`

func ingredientUnitOut(u *recipes.Unit) *IngredientUnitOut {
	if u == nil {
		return nil
	}
	return &IngredientUnitOut{
		ID: u.ID, Name: u.Name, PluralName: u.PluralName, Abbreviation: u.Abbreviation,
		PluralAbbreviation: u.PluralAbbreviation, UseAbbreviation: u.UseAbbreviation, Fraction: u.Fraction,
	}
}

func ingredientFoodOut(f *recipes.Food) *IngredientFoodOut {
	if f == nil {
		return nil
	}
	return &IngredientFoodOut{
		ID: f.ID, Name: f.Name, PluralName: f.PluralName, LabelID: f.LabelID,
		Substitutions: substitutionsOut(f.Substitutions),
	}
}

func (h *handlers) registerIngredients(a huma.API) {
	type input struct {
		Body struct {
			Lines []string `json:"lines" minItems:"1" maxItems:"500" maxLength:"2048" doc:"The ingredient lines, one ingredient in each"`
		}
	}
	type output struct{ Body ParsedIngredientsOut }

	const path = "/api/v1/ingredients/parse"
	huma.Register(a, huma.Operation{
		OperationID: "parse-ingredients", Method: http.MethodPost, Path: path,
		Summary: "Read ingredient lines", Description: parseIngredientsDoc,
		Tags: []string{"Recipes"}, Security: signedIn, DefaultStatus: http.StatusOK,
		Errors: []int{http.StatusUnauthorized, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *input) (*output, error) {
		sc, err := member(ctx)
		if err != nil {
			return nil, err
		}
		for _, line := range in.Body.Lines {
			if len(line) > ingredient.MaxLineLength {
				return nil, huma.Error422UnprocessableEntity("a line is longer than 2048 bytes")
			}
		}
		lines, err := h.Ingredients.Parse(ctx, sc, in.Body.Lines)
		if err != nil {
			return nil, h.fail(ctx, "parse ingredients", err)
		}
		out := &output{Body: ParsedIngredientsOut{Items: make([]ParsedIngredientOut, len(lines))}}
		for i, l := range lines {
			out.Body.Items[i] = ParsedIngredientOut{
				Input: l.Input, Quantity: l.Quantity, Unit: ingredientUnitOut(l.Unit), UnitText: l.UnitText,
				UnitName: l.UnitName, UnitPluralName: l.UnitPlural, Food: ingredientFoodOut(l.Food), FoodText: l.FoodText, Note: l.Note,
			}
		}
		return out, nil
	})
}
