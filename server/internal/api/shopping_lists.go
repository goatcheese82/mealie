package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/integrations"
	"github.com/goatcheese82/mealie/server/internal/shopping"
)

// ShoppingListSummaryOut is a shopping list without its items.
type ShoppingListSummaryOut struct {
	ID        uuid.UUID  `json:"id"`
	Name      string     `json:"name"`
	ItemCount int        `json:"itemCount" doc:"How many items the list has"`
	OpenCount int        `json:"openCount" doc:"How many of the items are not checked"`
	CreatedBy *uuid.UUID `json:"createdBy,omitempty" doc:"The person who made the list. Absent when the account is deleted."`
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt" doc:"Also changes when an item of the list changes"`
}

// ShoppingListsOut is the lists of a household.
type ShoppingListsOut struct {
	Items []ShoppingListSummaryOut `json:"items" nullable:"false"`
}

// ShoppingItemFoodOut is the food of an item.
type ShoppingItemFoodOut struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	PluralName string    `json:"pluralName"`
}

// ShoppingItemRecipeOut is the part of an item that comes from a recipe.
type ShoppingItemRecipeOut struct {
	RecipeID uuid.UUID `json:"recipeId"`
	Quantity float64   `json:"quantity" doc:"The quantity for one batch of the recipe, in the unit of the item"`
	Scale    float64   `json:"scale" doc:"How many batches of the recipe this item has"`
	Note     string    `json:"note" doc:"The note of the line in the recipe"`
}

// ShoppingItemOut is one line of a shopping list.
type ShoppingItemOut struct {
	ID         uuid.UUID               `json:"id"`
	Position   int                     `json:"position" doc:"The place in the list. Items are in this order."`
	Checked    bool                    `json:"checked"`
	Quantity   float64                 `json:"quantity" doc:"0 for an item without an amount"`
	Unit       *IngredientUnitOut      `json:"unit,omitempty"`
	Food       *ShoppingItemFoodOut    `json:"food,omitempty"`
	Note       string                  `json:"note"`
	LabelID    *uuid.UUID              `json:"labelId,omitempty" doc:"The label that the item shows below: its own label, or the label of its food"`
	OwnLabelID *uuid.UUID              `json:"ownLabelId,omitempty" doc:"The label that a person gave to the item. Absent when the item has the label of its food."`
	Recipes    []ShoppingItemRecipeOut `json:"recipes" nullable:"false" doc:"The parts of the item that come from recipes"`
	CreatedAt  time.Time               `json:"createdAt"`
	UpdatedAt  time.Time               `json:"updatedAt"`
}

// ShoppingListRecipeOut is a recipe that put items on a list.
type ShoppingListRecipeOut struct {
	Recipe RecipeSummaryOut `json:"recipe"`
	Scale  float64          `json:"scale" doc:"How many batches of the recipe the list has. 0 when only checked items have the recipe."`
}

// ShoppingListOut is a shopping list with its items.
type ShoppingListOut struct {
	ID        uuid.UUID               `json:"id"`
	Name      string                  `json:"name"`
	Items     []ShoppingItemOut       `json:"items" nullable:"false"`
	Recipes   []ShoppingListRecipeOut `json:"recipes" nullable:"false" doc:"The recipes that the items come from, by name"`
	Labels    []LabelOut              `json:"labels" nullable:"false" doc:"All labels of your group, in the order of this list"`
	CreatedBy *uuid.UUID              `json:"createdBy,omitempty"`
	CreatedAt time.Time               `json:"createdAt"`
	UpdatedAt time.Time               `json:"updatedAt" doc:"Also changes when an item of the list changes"`
}

// ShoppingRecipeLineOut is a line of a recipe that can go on a list.
type ShoppingRecipeLineOut struct {
	ID       uuid.UUID            `json:"id" doc:"The id of the line, for ingredientIds"`
	Quantity float64              `json:"quantity" doc:"For one batch. 0 for a line without an amount."`
	Unit     *IngredientUnitOut   `json:"unit,omitempty"`
	Food     *ShoppingItemFoodOut `json:"food,omitempty"`
	Note     string               `json:"note"`
	Recipe   *RecipeRefOut        `json:"recipe,omitempty" doc:"Another recipe used as this line. The line brings the lines of that recipe to the list."`
	OnHand   bool                 `json:"onHand" doc:"True when your household has the food of this line"`
}

// ShoppingRecipeLinesOut is a recipe with the lines that can go on a list.
type ShoppingRecipeLinesOut struct {
	Recipe RecipeSummaryOut        `json:"recipe"`
	Lines  []ShoppingRecipeLineOut `json:"lines" nullable:"false"`
}

// ShoppingRecipesLinesOut is the answer for the lines of recipes.
type ShoppingRecipesLinesOut struct {
	Items []ShoppingRecipeLinesOut `json:"items" nullable:"false"`
}

func shoppingUnitOut(u *shopping.Unit) *IngredientUnitOut {
	if u == nil {
		return nil
	}
	return &IngredientUnitOut{
		ID: u.ID, Name: u.Name, PluralName: u.PluralName, Abbreviation: u.Abbreviation,
		PluralAbbreviation: u.PluralAbbreviation, UseAbbreviation: u.UseAbbreviation, Fraction: u.Fraction,
	}
}

// ShoppingListBody is what a person writes for a list.
type ShoppingListBody struct {
	Name string `json:"name" minLength:"1" maxLength:"256"`
}

// ShoppingItemBody is what a person writes for an item.
type ShoppingItemBody struct {
	Quantity float64    `json:"quantity,omitempty" minimum:"0" maximum:"1000000" doc:"Leave out for an item without an amount"`
	UnitID   *uuid.UUID `json:"unitId,omitempty" doc:"A unit of your group"`
	FoodID   *uuid.UUID `json:"foodId,omitempty" doc:"A food of your group. Necessary when there is no note."`
	Note     string     `json:"note,omitempty" maxLength:"1000" doc:"Necessary when there is no food"`
	LabelID  *uuid.UUID `json:"labelId,omitempty" doc:"A label of your group. Leave out for the label of the food."`
}

func (b ShoppingItemBody) input() shopping.ItemInput {
	return shopping.ItemInput{Quantity: b.Quantity, UnitID: b.UnitID, FoodID: b.FoodID, LabelID: b.LabelID, Note: b.Note}
}

func shoppingListOut(l shopping.List) ShoppingListOut {
	out := ShoppingListOut{
		ID: l.ID, Name: l.Name, CreatedBy: l.UserID, CreatedAt: l.CreatedAt, UpdatedAt: l.UpdatedAt,
		Items:   make([]ShoppingItemOut, 0, len(l.Items)),
		Recipes: make([]ShoppingListRecipeOut, 0, len(l.Recipes)),
		Labels:  make([]LabelOut, 0, len(l.Labels)),
	}
	for _, it := range l.Items {
		item := ShoppingItemOut{
			ID: it.ID, Position: int(it.Position), Checked: it.Checked, Quantity: it.Quantity, Note: it.Note,
			LabelID: it.LabelID, OwnLabelID: it.OwnLabelID, CreatedAt: it.CreatedAt, UpdatedAt: it.UpdatedAt,
			Recipes: make([]ShoppingItemRecipeOut, 0, len(it.Parts)),
		}
		item.Unit = shoppingUnitOut(it.Unit)
		if f := it.Food; f != nil {
			item.Food = &ShoppingItemFoodOut{ID: f.ID, Name: f.Name, PluralName: f.PluralName}
		}
		for _, p := range it.Parts {
			item.Recipes = append(item.Recipes, ShoppingItemRecipeOut{RecipeID: p.RecipeID, Quantity: p.Quantity, Scale: p.Scale, Note: p.Note})
		}
		out.Items = append(out.Items, item)
	}
	for _, r := range l.Recipes {
		out.Recipes = append(out.Recipes, ShoppingListRecipeOut{Recipe: recipeSummaryOut(r.Recipe), Scale: r.Scale})
	}
	for _, lb := range l.Labels {
		out.Labels = append(out.Labels, LabelOut{ID: lb.ID, Name: lb.Name, Color: lb.Color})
	}
	return out
}

const shoppingListDoc = `A shopping list is for your household. Every person of the household can read and change it. A household can have 100 lists, and a list can have 1000 items.

Each operation that changes the items of a list answers with the whole list, so a client always has the list as it is.`

const shoppingMergeDoc = `An item is a food, or only a note such as "paper towels". An item can have a quantity and a unit.

Two items that are not checked become one item when they are the same thing: the same food, or no food and the same note. Their units must be the same, or the two units must have a standard measure of the same kind (two volumes or two weights). The quantities add. With different units, the result is in the larger unit, or in the smaller unit when it is less than 1 of the larger unit. The notes of the two are joined with " | ". The parts from recipes stay with the item.

This happens when an item goes on the list, when an item changes, and when a checked item is not checked any more. Checked items do not merge.`

const shoppingRecipeDoc = `Puts the lines of recipes on the list, as items that merge with the items of the list. A line that is another recipe gives the lines of that recipe.

Without ingredientIds, all lines go on the list except the ones for a food that your household has on hand. With ingredientIds, only those lines go on the list. A line that is another recipe then brings the lines of that recipe.

Each item knows which recipes it comes from, and how much each recipe gave. The recipes of a list, and the batches of each one, come from the items that are not checked.`

const shoppingLinesDoc = `Gives the lines of recipes before they go on a list, so that a person can choose the lines. Send the ids of the chosen lines as ingredientIds when you put the recipe on a list.

The answer has the recipes in the order of recipeIds. A recipe that is not in your group is not in the answer. A line that is another recipe is one line here. A line without a food, a note and an original text is not in the answer, because it cannot go on a list.

onHand is true for a food that your household has. A recipe that goes on a list without ingredientIds leaves those lines out.`

func (h *handlers) registerShoppingLists(a huma.API) {
	tags := []string{"Shopping lists"}
	errs := []int{http.StatusUnauthorized, http.StatusNotFound, http.StatusUnprocessableEntity}
	type listOutput struct{ Body ShoppingListOut }
	type idInput struct {
		ID uuid.UUID `path:"id"`
	}
	answer := func(ctx context.Context, what string, l shopping.List, err error) (*listOutput, error) {
		if err != nil {
			return nil, h.fail(ctx, what, err)
		}
		return &listOutput{Body: shoppingListOut(l)}, nil
	}

	huma.Register(a, huma.Operation{
		OperationID: "list-shopping-lists", Method: http.MethodGet, Path: "/api/v1/shopping-lists",
		Summary: "Shopping lists of your household", Description: shoppingListDoc + "\n\nThe newest list is first.",
		Tags: tags, Security: signedIn, Errors: []int{http.StatusUnauthorized},
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body ShoppingListsOut }, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		lists, err := h.Shopping.Lists(ctx, who)
		if err != nil {
			return nil, h.fail(ctx, "list shopping lists", err)
		}
		out := &struct{ Body ShoppingListsOut }{Body: ShoppingListsOut{Items: make([]ShoppingListSummaryOut, 0, len(lists))}}
		for _, l := range lists {
			out.Body.Items = append(out.Body.Items, ShoppingListSummaryOut{
				ID: l.ID, Name: l.Name, ItemCount: int(l.ItemCount), OpenCount: int(l.OpenCount),
				CreatedBy: l.UserID, CreatedAt: l.CreatedAt, UpdatedAt: l.UpdatedAt,
			})
		}
		return out, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "create-shopping-list", Method: http.MethodPost, Path: "/api/v1/shopping-lists",
		Summary: "Make a shopping list", Description: shoppingListDoc,
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusCreated,
		Errors: []int{http.StatusUnauthorized, http.StatusConflict, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *struct{ Body ShoppingListBody }) (*listOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		l, err := h.Shopping.Create(ctx, who, in.Body.Name)
		if err == nil {
			h.emit(ctx, integrations.ShoppingListCreated, l.Name, shoppingPath(l.ID))
		}
		return answer(ctx, "create shopping list", l, err)
	})

	huma.Register(a, huma.Operation{
		OperationID: "list-shopping-recipe-lines", Method: http.MethodGet, Path: "/api/v1/shopping-lists/recipe-lines",
		Summary: "The lines of recipes that can go on a shopping list", Description: shoppingLinesDoc,
		Tags: tags, Security: signedIn, Errors: []int{http.StatusUnauthorized, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *struct {
		RecipeIDs []uuid.UUID `query:"recipeIds,explode" minItems:"1" maxItems:"50" required:"true" doc:"Recipes of your group. Repeat the parameter for each recipe."`
	}) (*struct{ Body ShoppingRecipesLinesOut }, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		found, err := h.Shopping.Lines(ctx, who, in.RecipeIDs)
		if err != nil {
			return nil, h.fail(ctx, "list shopping recipe lines", err)
		}
		out := &struct{ Body ShoppingRecipesLinesOut }{Body: ShoppingRecipesLinesOut{Items: make([]ShoppingRecipeLinesOut, 0, len(found))}}
		for _, r := range found {
			item := ShoppingRecipeLinesOut{Recipe: recipeSummaryOut(r.Recipe), Lines: make([]ShoppingRecipeLineOut, 0, len(r.Lines))}
			for _, l := range r.Lines {
				line := ShoppingRecipeLineOut{ID: l.ID, Quantity: l.Quantity, Unit: shoppingUnitOut(l.Unit), Note: l.Note, OnHand: l.OnHand}
				if f := l.Food; f != nil {
					line.Food = &ShoppingItemFoodOut{ID: f.ID, Name: f.Name, PluralName: f.PluralName}
				}
				if ref := l.Recipe; ref != nil {
					line.Recipe = &RecipeRefOut{ID: ref.ID, Name: ref.Name, Slug: ref.Slug}
				}
				item.Lines = append(item.Lines, line)
			}
			out.Body.Items = append(out.Body.Items, item)
		}
		return out, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "get-shopping-list", Method: http.MethodGet, Path: "/api/v1/shopping-lists/{id}",
		Summary: "A shopping list with its items", Description: shoppingListDoc + "\n\nThe items are in the order of their positions. The labels are all labels of your group, in the order of this list, so a client can show the items of each label together.",
		Tags: tags, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, in *idInput) (*listOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		l, err := h.Shopping.Get(ctx, who, in.ID)
		return answer(ctx, "get shopping list", l, err)
	})

	huma.Register(a, huma.Operation{
		OperationID: "rename-shopping-list", Method: http.MethodPut, Path: "/api/v1/shopping-lists/{id}",
		Summary: "Give a shopping list a new name",
		Tags:    tags, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, in *struct {
		ID   uuid.UUID `path:"id"`
		Body ShoppingListBody
	}) (*listOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		l, err := h.Shopping.Rename(ctx, who, in.ID, in.Body.Name)
		if err == nil {
			h.emit(ctx, integrations.ShoppingListUpdated, l.Name, shoppingPath(l.ID))
		}
		return answer(ctx, "rename shopping list", l, err)
	})

	huma.Register(a, huma.Operation{
		OperationID: "delete-shopping-list", Method: http.MethodDelete, Path: "/api/v1/shopping-lists/{id}",
		Summary: "Remove a shopping list and its items",
		Tags:    tags, Security: signedIn, DefaultStatus: http.StatusNoContent, Errors: errs,
	}, func(ctx context.Context, in *idInput) (*struct{}, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		old, err := h.Shopping.Get(ctx, who, in.ID)
		if err != nil {
			return nil, h.fail(ctx, "delete shopping list", err)
		}
		if err := h.Shopping.Delete(ctx, who, in.ID); err != nil {
			return nil, h.fail(ctx, "delete shopping list", err)
		}
		h.emit(ctx, integrations.ShoppingListDeleted, old.Name, "")
		return nil, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "add-shopping-list-items", Method: http.MethodPost, Path: "/api/v1/shopping-lists/{id}/items",
		Summary: "Put items on a shopping list", Description: shoppingMergeDoc + "\n\nAn item that does not merge goes to the end of the list.",
		Tags: tags, Security: signedIn,
		Errors: append([]int{http.StatusConflict}, errs...),
	}, func(ctx context.Context, in *struct {
		ID   uuid.UUID `path:"id"`
		Body struct {
			Items []ShoppingItemBody `json:"items" minItems:"1" maxItems:"200"`
		}
	}) (*listOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		items := make([]shopping.ItemInput, len(in.Body.Items))
		for i, b := range in.Body.Items {
			items[i] = b.input()
		}
		l, err := h.Shopping.AddItems(ctx, who, in.ID, items)
		if err == nil {
			h.emit(ctx, integrations.ShoppingListUpdated, l.Name, shoppingPath(l.ID))
		}
		return answer(ctx, "add shopping list items", l, err)
	})

	huma.Register(a, huma.Operation{
		OperationID: "update-shopping-list-item", Method: http.MethodPut, Path: "/api/v1/shopping-lists/{id}/items/{itemId}",
		Summary: "Change an item of a shopping list", Description: shoppingMergeDoc + "\n\nThe body replaces the quantity, the unit, the food, the note and the label of the item. When the item merges into another item, its id is not in the answer any more.",
		Tags: tags, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, in *struct {
		ID     uuid.UUID `path:"id"`
		ItemID uuid.UUID `path:"itemId"`
		Body   struct {
			ShoppingItemBody
			Checked bool `json:"checked,omitempty"`
		}
	}) (*listOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		l, err := h.Shopping.UpdateItem(ctx, who, in.ID, in.ItemID, in.Body.input(), in.Body.Checked)
		return answer(ctx, "update shopping list item", l, err)
	})

	huma.Register(a, huma.Operation{
		OperationID: "delete-shopping-list-item", Method: http.MethodDelete, Path: "/api/v1/shopping-lists/{id}/items/{itemId}",
		Summary: "Remove an item from a shopping list",
		Tags:    tags, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, in *struct {
		ID     uuid.UUID `path:"id"`
		ItemID uuid.UUID `path:"itemId"`
	}) (*listOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		l, err := h.Shopping.DeleteItem(ctx, who, in.ID, in.ItemID)
		return answer(ctx, "delete shopping list item", l, err)
	})

	huma.Register(a, huma.Operation{
		OperationID: "check-shopping-list-items", Method: http.MethodPut, Path: "/api/v1/shopping-lists/{id}/checked",
		Summary: "Check or uncheck items", Description: "Sets checked for the items of itemIds, or for all items of the list when itemIds is absent. An id that the list does not have is ignored, because another person can remove an item at the same time.\n\nAn item that is not checked any more merges with an item that is the same thing.",
		Tags: tags, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, in *struct {
		ID   uuid.UUID `path:"id"`
		Body struct {
			Checked bool        `json:"checked"`
			ItemIDs []uuid.UUID `json:"itemIds,omitempty" maxItems:"1000" doc:"Leave out for all items of the list"`
		}
	}) (*listOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		l, err := h.Shopping.SetChecked(ctx, who, in.ID, in.Body.ItemIDs, in.Body.Checked)
		return answer(ctx, "check shopping list items", l, err)
	})

	huma.Register(a, huma.Operation{
		OperationID: "delete-checked-shopping-list-items", Method: http.MethodDelete, Path: "/api/v1/shopping-lists/{id}/checked-items",
		Summary: "Remove the checked items of a shopping list",
		Tags:    tags, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, in *idInput) (*listOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		l, err := h.Shopping.DeleteChecked(ctx, who, in.ID)
		return answer(ctx, "delete checked shopping list items", l, err)
	})

	huma.Register(a, huma.Operation{
		OperationID: "order-shopping-list-items", Method: http.MethodPut, Path: "/api/v1/shopping-lists/{id}/order",
		Summary: "Put items of a shopping list in a new order", Description: "The items of itemIds get the places that they have now, in the order of itemIds. The other items stay where they are, so a client can send only the items of one label. An id that the list does not have is ignored.",
		Tags: tags, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, in *struct {
		ID   uuid.UUID `path:"id"`
		Body struct {
			ItemIDs []uuid.UUID `json:"itemIds" minItems:"1" maxItems:"1000"`
		}
	}) (*listOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		l, err := h.Shopping.Order(ctx, who, in.ID, in.Body.ItemIDs)
		return answer(ctx, "order shopping list items", l, err)
	})

	huma.Register(a, huma.Operation{
		OperationID: "order-shopping-list-labels", Method: http.MethodPut, Path: "/api/v1/shopping-lists/{id}/label-order",
		Summary: "Set the order of the labels on a shopping list", Description: "The order is for this list only, for example the order of the aisles of one shop. The labels that labelIds does not have come after them, by name. An empty labelIds puts all labels in the order of their names.",
		Tags: tags, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, in *struct {
		ID   uuid.UUID `path:"id"`
		Body struct {
			LabelIDs []uuid.UUID `json:"labelIds" maxItems:"1000" nullable:"false"`
		}
	}) (*listOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		l, err := h.Shopping.SetLabelOrder(ctx, who, in.ID, in.Body.LabelIDs)
		return answer(ctx, "order shopping list labels", l, err)
	})

	huma.Register(a, huma.Operation{
		OperationID: "add-shopping-list-recipes", Method: http.MethodPost, Path: "/api/v1/shopping-lists/{id}/recipes",
		Summary: "Put the ingredients of recipes on a shopping list", Description: shoppingRecipeDoc,
		Tags: tags, Security: signedIn,
		Errors: append([]int{http.StatusConflict}, errs...),
	}, func(ctx context.Context, in *struct {
		ID   uuid.UUID `path:"id"`
		Body struct {
			Recipes []struct {
				RecipeID      uuid.UUID   `json:"recipeId" doc:"A recipe of your group"`
				Scale         float64     `json:"scale,omitempty" exclusiveMinimum:"0" maximum:"1000" doc:"How many batches. 1 when absent."`
				IngredientIDs []uuid.UUID `json:"ingredientIds,omitempty" maxItems:"500" doc:"The lines of the recipe to use. Leave out for all lines except the foods that your household has on hand."`
			} `json:"recipes" minItems:"1" maxItems:"50"`
		}
	}) (*listOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		recipes := make([]shopping.RecipeInput, len(in.Body.Recipes))
		for i, r := range in.Body.Recipes {
			recipes[i] = shopping.RecipeInput{RecipeID: r.RecipeID, Scale: r.Scale, IngredientIDs: r.IngredientIDs}
		}
		l, err := h.Shopping.AddRecipes(ctx, who, in.ID, recipes)
		if err == nil {
			h.emit(ctx, integrations.ShoppingListUpdated, l.Name, shoppingPath(l.ID))
		}
		return answer(ctx, "add shopping list recipes", l, err)
	})

	huma.Register(a, huma.Operation{
		OperationID: "remove-shopping-list-recipe", Method: http.MethodDelete, Path: "/api/v1/shopping-lists/{id}/recipes/{recipeId}",
		Summary: "Take a recipe off a shopping list", Description: "Each item that is not checked loses what the recipe gave to it: its quantity goes down, and the item goes off the list when nothing is left and no other recipe has a part in it. Checked items stay as they are.\n\nWith batches, only that many batches of the recipe go off the list. The answer is 404 when no item that is not checked has the recipe.",
		Tags: tags, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, in *struct {
		ID       uuid.UUID `path:"id"`
		RecipeID uuid.UUID `path:"recipeId"`
		Batches  float64   `query:"batches" minimum:"0" maximum:"1000" doc:"How many batches to take off. Leave out, or 0, for all of them."`
	}) (*listOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		l, err := h.Shopping.RemoveRecipe(ctx, who, in.ID, in.RecipeID, in.Batches)
		return answer(ctx, "remove shopping list recipe", l, err)
	})
}

// shoppingPath is the page of a shopping list in the web app.
func shoppingPath(id uuid.UUID) string { return "/shopping/" + id.String() }
