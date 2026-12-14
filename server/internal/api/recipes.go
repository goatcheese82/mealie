package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/recipes"
)

// RecipeSettings are the switches on a recipe.
type RecipeSettings struct {
	Public          bool `json:"public" doc:"People outside the group can view the recipe, when the household allows public pages"`
	ShowNutrition   bool `json:"showNutrition"`
	ShowAssets      bool `json:"showAssets"`
	LandscapeView   bool `json:"landscapeView"`
	DisableComments bool `json:"disableComments"`
	Locked          bool `json:"locked" doc:"Only the owner and admins can edit. Only they can change this setting."`
}

// Nutrition is the nutrition of one serving. The amounts are text, for example "250 kcal".
type Nutrition struct {
	Calories              string `json:"calories,omitempty" maxLength:"64"`
	CarbohydrateContent   string `json:"carbohydrateContent,omitempty" maxLength:"64"`
	CholesterolContent    string `json:"cholesterolContent,omitempty" maxLength:"64"`
	FatContent            string `json:"fatContent,omitempty" maxLength:"64"`
	FiberContent          string `json:"fiberContent,omitempty" maxLength:"64"`
	ProteinContent        string `json:"proteinContent,omitempty" maxLength:"64"`
	SaturatedFatContent   string `json:"saturatedFatContent,omitempty" maxLength:"64"`
	SodiumContent         string `json:"sodiumContent,omitempty" maxLength:"64"`
	SugarContent          string `json:"sugarContent,omitempty" maxLength:"64"`
	TransFatContent       string `json:"transFatContent,omitempty" maxLength:"64"`
	UnsaturatedFatContent string `json:"unsaturatedFatContent,omitempty" maxLength:"64"`
}

// RecipeSummaryOut is a recipe as lists show it.
type RecipeSummaryOut struct {
	ID             uuid.UUID         `json:"id"`
	Name           string            `json:"name"`
	Slug           string            `json:"slug"`
	Description    string            `json:"description"`
	HouseholdID    uuid.UUID         `json:"householdId"`
	OwnerID        *uuid.UUID        `json:"ownerId,omitempty" doc:"Absent when the owner's account is deleted"`
	PrepTime       string            `json:"prepTime" doc:"The time as the cook wrote it"`
	PerformTime    string            `json:"performTime"`
	TotalTime      string            `json:"totalTime"`
	PrepSeconds    *int32            `json:"prepSeconds,omitempty" doc:"The time in seconds, when it is known"`
	PerformSeconds *int32            `json:"performSeconds,omitempty"`
	TotalSeconds   *int32            `json:"totalSeconds,omitempty"`
	Servings       float64           `json:"servings" doc:"0 when not set"`
	YieldQuantity  float64           `json:"yieldQuantity" doc:"The 24 of \"24 cookies\". 0 when not set."`
	YieldText      string            `json:"yieldText" doc:"The \"cookies\" of \"24 cookies\""`
	SourceURL      string            `json:"sourceUrl"`
	Tags           []OrganizerRefOut `json:"tags" nullable:"false"`
	Categories     []OrganizerRefOut `json:"categories" nullable:"false"`
	Tools          []OrganizerRefOut `json:"tools" nullable:"false"`
	Image          *RecipeImageOut   `json:"image,omitempty" doc:"Absent when the recipe has no image"`
	Marks          *RecipeMarksOut   `json:"marks,omitempty" doc:"The rating, your favorite and the last time your household made it. In the recipe list and on a recipe. Absent in the other places that show a recipe."`
	CreatedAt      time.Time         `json:"createdAt"`
	UpdatedAt      time.Time         `json:"updatedAt"`
}

// IngredientUnitOut is the unit of an ingredient line.
type IngredientUnitOut struct {
	ID                 uuid.UUID `json:"id"`
	Name               string    `json:"name"`
	PluralName         string    `json:"pluralName"`
	Abbreviation       string    `json:"abbreviation"`
	PluralAbbreviation string    `json:"pluralAbbreviation"`
	UseAbbreviation    bool      `json:"useAbbreviation"`
	Fraction           bool      `json:"fraction"`
}

// IngredientFoodOut is the food of an ingredient line.
type IngredientFoodOut struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	PluralName string     `json:"pluralName"`
	LabelID    *uuid.UUID `json:"labelId,omitempty"`
	// Substitutions come from the food, so they are the same in every recipe.
	Substitutions []SubstitutionOut `json:"substitutions" nullable:"false" doc:"What can be used in place of this food in every recipe. Change them on the food."`
}

// RecipeRefOut names another recipe.
type RecipeRefOut struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Slug string    `json:"slug"`
}

// RecipeIngredientOut is one line of an ingredient list.
type RecipeIngredientOut struct {
	ID           uuid.UUID          `json:"id"`
	Title        string             `json:"title" doc:"A section heading shown above this line"`
	Quantity     *float64           `json:"quantity,omitempty"`
	Unit         *IngredientUnitOut `json:"unit,omitempty"`
	Food         *IngredientFoodOut `json:"food,omitempty"`
	Note         string             `json:"note"`
	OriginalText string             `json:"originalText" doc:"The line before it was split into quantity, unit and food"`
	Recipe       *RecipeRefOut      `json:"recipe,omitempty" doc:"Another recipe used as this ingredient"`
	// Substitutions are the ones of this line. The food can have more.
	Substitutions []SubstitutionOut `json:"substitutions" nullable:"false" doc:"What can be used in place of this ingredient in this recipe only"`
}

// RecipeInstructionOut is one step.
type RecipeInstructionOut struct {
	ID              uuid.UUID   `json:"id"`
	Title           string      `json:"title" doc:"A section heading shown above this step"`
	Summary         string      `json:"summary"`
	Text            string      `json:"text" doc:"Markdown"`
	DurationSeconds *int32      `json:"durationSeconds,omitempty"`
	IngredientIDs   []uuid.UUID `json:"ingredientIds" nullable:"false" doc:"The ingredients this step uses"`
}

// RecipeNoteOut is a note below the recipe.
type RecipeNoteOut struct {
	ID    uuid.UUID `json:"id"`
	Title string    `json:"title"`
	Text  string    `json:"text" doc:"Markdown"`
}

// RecipeOut is a recipe with everything on it.
type RecipeOut struct {
	RecipeSummaryOut
	Nutrition    Nutrition              `json:"nutrition"`
	Extras       map[string]any         `json:"extras" doc:"Free-form data for integrations"`
	Settings     RecipeSettings         `json:"settings"`
	Ingredients  []RecipeIngredientOut  `json:"ingredients" nullable:"false"`
	Instructions []RecipeInstructionOut `json:"instructions" nullable:"false"`
	Notes        []RecipeNoteOut        `json:"notes" nullable:"false"`
	Assets       []RecipeAssetOut       `json:"assets" nullable:"false" doc:"Files attached to the recipe"`
	CanEdit      bool                   `json:"canEdit" doc:"True when you can edit this recipe"`
	CanDelete    bool                   `json:"canDelete" doc:"True when you can delete this recipe"`
}

// RecipeIngredientBody is an ingredient line to save.
type RecipeIngredientBody struct {
	ID           *uuid.UUID `json:"id,omitempty" doc:"Send the id of a saved line to keep it. You can also send a new UUID and name it in a step's ingredientIds: the server keeps the link and gives the line its own id."`
	Title        string     `json:"title,omitempty" maxLength:"256"`
	Quantity     *float64   `json:"quantity,omitempty" minimum:"0"`
	UnitID       *uuid.UUID `json:"unitId,omitempty"`
	FoodID       *uuid.UUID `json:"foodId,omitempty"`
	Note         string     `json:"note,omitempty" maxLength:"2048"`
	OriginalText string     `json:"originalText,omitempty" maxLength:"2048"`
	RecipeID     *uuid.UUID `json:"recipeId,omitempty" doc:"Another recipe used as this ingredient"`
	// Substitutions replaces the list the line had.
	Substitutions []SubstitutionBody `json:"substitutions,omitempty" maxItems:"20" doc:"What can be used in place of this ingredient in this recipe only. A food named twice is saved one time."`
}

// RecipeInstructionBody is a step to save.
type RecipeInstructionBody struct {
	ID              *uuid.UUID  `json:"id,omitempty" doc:"Send the id of a saved step to keep it"`
	Title           string      `json:"title,omitempty" maxLength:"256"`
	Summary         string      `json:"summary,omitempty" maxLength:"256"`
	Text            string      `json:"text,omitempty" maxLength:"20000"`
	DurationSeconds *int32      `json:"durationSeconds,omitempty" minimum:"0"`
	IngredientIDs   []uuid.UUID `json:"ingredientIds,omitempty" maxItems:"500" doc:"Ids from this request's ingredients"`
}

// RecipeNoteBody is a note to save.
type RecipeNoteBody struct {
	Title string `json:"title,omitempty" maxLength:"256"`
	Text  string `json:"text,omitempty" maxLength:"20000"`
}

// RecipeBody is the full content of a recipe. The server stores exactly
// what you send: a list you leave out is empty on the saved recipe.
type RecipeBody struct {
	Name           string                  `json:"name" minLength:"1" maxLength:"256"`
	Description    string                  `json:"description,omitempty" maxLength:"10000"`
	PrepTime       string                  `json:"prepTime,omitempty" maxLength:"64" doc:"Free text, for example \"20 minutes\""`
	PerformTime    string                  `json:"performTime,omitempty" maxLength:"64"`
	TotalTime      string                  `json:"totalTime,omitempty" maxLength:"64"`
	PrepSeconds    *int32                  `json:"prepSeconds,omitempty" minimum:"0" doc:"Leave out to let the server read prepTime"`
	PerformSeconds *int32                  `json:"performSeconds,omitempty" minimum:"0"`
	TotalSeconds   *int32                  `json:"totalSeconds,omitempty" minimum:"0"`
	Servings       float64                 `json:"servings,omitempty" minimum:"0"`
	YieldQuantity  float64                 `json:"yieldQuantity,omitempty" minimum:"0"`
	YieldText      string                  `json:"yieldText,omitempty" maxLength:"128"`
	SourceURL      string                  `json:"sourceUrl,omitempty" maxLength:"2048"`
	Nutrition      *Nutrition              `json:"nutrition,omitempty"`
	Extras         map[string]any          `json:"extras,omitempty"`
	Settings       *RecipeSettings         `json:"settings,omitempty" doc:"Leave out for the defaults on a new recipe, or to keep the saved settings"`
	Ingredients    []RecipeIngredientBody  `json:"ingredients,omitempty" maxItems:"500"`
	Instructions   []RecipeInstructionBody `json:"instructions,omitempty" maxItems:"500"`
	Notes          []RecipeNoteBody        `json:"notes,omitempty" maxItems:"100"`
	TagIDs         []uuid.UUID             `json:"tagIds,omitempty" maxItems:"100"`
	CategoryIDs    []uuid.UUID             `json:"categoryIds,omitempty" maxItems:"100"`
	ToolIDs        []uuid.UUID             `json:"toolIds,omitempty" maxItems:"100"`
}

func (b RecipeBody) input() (recipes.Input, error) {
	in := recipes.Input{
		Name: b.Name, Description: b.Description,
		PrepTime: b.PrepTime, PerformTime: b.PerformTime, TotalTime: b.TotalTime,
		PrepSeconds: b.PrepSeconds, PerformSeconds: b.PerformSeconds, TotalSeconds: b.TotalSeconds,
		Servings: b.Servings, YieldQuantity: b.YieldQuantity, YieldText: b.YieldText, SourceURL: b.SourceURL,
		Extras: b.Extras, TagIDs: b.TagIDs, CategoryIDs: b.CategoryIDs, ToolIDs: b.ToolIDs,
	}
	if b.Nutrition != nil {
		raw, err := json.Marshal(b.Nutrition)
		if err != nil {
			return in, err
		}
		if err := json.Unmarshal(raw, &in.Nutrition); err != nil {
			return in, err
		}
	}
	if s := b.Settings; s != nil {
		in.Settings = &recipes.Settings{
			Public: s.Public, ShowNutrition: s.ShowNutrition, ShowAssets: s.ShowAssets,
			LandscapeView: s.LandscapeView, DisableComments: s.DisableComments, Locked: s.Locked,
		}
	}
	for _, i := range b.Ingredients {
		subs, err := substitutionInputs(i.Substitutions)
		if err != nil {
			return in, err
		}
		in.Ingredients = append(in.Ingredients, recipes.IngredientInput{
			ID: i.ID, Title: i.Title, Quantity: i.Quantity, UnitID: i.UnitID, FoodID: i.FoodID,
			Note: i.Note, OriginalText: i.OriginalText, ReferencedRecipeID: i.RecipeID, Substitutions: subs,
		})
	}
	for _, s := range b.Instructions {
		in.Instructions = append(in.Instructions, recipes.InstructionInput{
			ID: s.ID, Title: s.Title, Summary: s.Summary, Text: s.Text,
			DurationSeconds: s.DurationSeconds, IngredientIDs: s.IngredientIDs,
		})
	}
	for _, n := range b.Notes {
		in.Notes = append(in.Notes, recipes.NoteInput{Title: n.Title, Text: n.Text})
	}
	return in, nil
}

// OrganizerRefOut names a tag, category or tool of a recipe.
type OrganizerRefOut struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Slug string    `json:"slug"`
}

func refsOut(refs []recipes.Ref) []OrganizerRefOut {
	out := make([]OrganizerRefOut, 0, len(refs))
	for _, r := range refs {
		out = append(out, OrganizerRefOut{ID: r.ID, Name: r.Name, Slug: r.Slug})
	}
	return out
}

func recipeSummaryOut(s recipes.Summary) RecipeSummaryOut {
	return RecipeSummaryOut{
		ID: s.ID, Name: s.Name, Slug: s.Slug, Description: s.Description, HouseholdID: s.HouseholdID, OwnerID: s.UserID,
		PrepTime: s.PrepTime, PerformTime: s.PerformTime, TotalTime: s.TotalTime,
		PrepSeconds: s.PrepSeconds, PerformSeconds: s.PerformSeconds, TotalSeconds: s.TotalSeconds,
		Servings: s.Servings, YieldQuantity: s.YieldQuantity, YieldText: s.YieldText, SourceURL: s.SourceUrl,
		Tags: refsOut(s.Tags), Categories: refsOut(s.Categories), Tools: refsOut(s.Tools),
		Image:     recipeImageOut(s.ID, s.ImageVersion),
		CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt,
	}
}

func recipeOut(r recipes.Recipe) RecipeOut {
	out := RecipeOut{
		RecipeSummaryOut: recipeSummaryOut(r.Summary),
		Extras:           map[string]any{},
		Settings: RecipeSettings{
			Public: r.IsPublic, ShowNutrition: r.ShowNutrition, ShowAssets: r.ShowAssets,
			LandscapeView: r.LandscapeView, DisableComments: r.DisableComments, Locked: r.Locked,
		},
		Ingredients:  make([]RecipeIngredientOut, 0, len(r.Ingredients)),
		Instructions: make([]RecipeInstructionOut, 0, len(r.Instructions)),
		Notes:        make([]RecipeNoteOut, 0, len(r.Notes)),
		Assets:       make([]RecipeAssetOut, 0, len(r.Assets)),
		CanEdit:      r.CanEdit,
		CanDelete:    r.CanDelete,
	}
	_ = json.Unmarshal(r.Nutrition, &out.Nutrition)
	_ = json.Unmarshal(r.Extras, &out.Extras)
	for _, a := range r.Assets {
		out.Assets = append(out.Assets, recipeAssetOut(a))
	}
	for _, i := range r.Ingredients {
		line := RecipeIngredientOut{
			ID: i.ID, Title: i.Title, Quantity: i.Quantity, Note: i.Note, OriginalText: i.OriginalText,
			Substitutions: substitutionsOut(i.Substitutions),
		}
		line.Unit, line.Food = ingredientUnitOut(i.Unit), ingredientFoodOut(i.Food)
		if ref := i.Recipe; ref != nil {
			line.Recipe = &RecipeRefOut{ID: ref.ID, Name: ref.Name, Slug: ref.Slug}
		}
		out.Ingredients = append(out.Ingredients, line)
	}
	for _, s := range r.Instructions {
		out.Instructions = append(out.Instructions, RecipeInstructionOut{
			ID: s.ID, Title: s.Title, Summary: s.Summary, Text: s.Text,
			DurationSeconds: s.DurationSeconds, IngredientIDs: orEmpty(s.IngredientIDs),
		})
	}
	for _, n := range r.Notes {
		out.Notes = append(out.Notes, RecipeNoteOut{ID: n.ID, Title: n.Title, Text: n.Text})
	}
	return out
}

// actor returns the signed-in user as the recipes package sees them.
func actor(ctx context.Context) (recipes.Actor, error) {
	p, err := principal(ctx)
	if err != nil {
		return recipes.Actor{}, err
	}
	return recipes.Actor{UserID: p.User.ID, GroupID: p.User.GroupID, HouseholdID: p.User.HouseholdID, Admin: p.User.IsAdmin}, nil
}

const recipeFilterDoc = "A filter expression. Join conditions with AND and OR, and group them with parentheses. " +
	"Operators: =, !=, <, <=, >, >=, LIKE, NOT LIKE, IN, NOT IN, CONTAINS ALL, IS NULL, IS NOT NULL. " +
	"Lists go in square brackets. Dates can be $NOW with an offset such as $NOW-30d. " +
	"Example: tags.slug IN [\"dinner\", \"quick\"] AND totalSeconds <= 1800. Fields: "

func (h *handlers) registerRecipes(a huma.API) {
	tags := []string{"Recipes"}
	type listInput struct {
		Q      string `query:"q" maxLength:"200" doc:"Search text. Every word must be in the name, the description or the ingredients."`
		Filter string `query:"filter" maxLength:"2000"`
		// Cookbook is before Sort so that the docs have the two ways to limit the list together.
		Cookbook string `query:"cookbook" maxLength:"128" doc:"The id or the slug of a cookbook of your group. Only the recipes of the cookbook are in the list. With filter too, a recipe must pass the two."`
		Sort     string `query:"sort" enum:"relevance,name,createdAt,updatedAt,rating,lastMade,random" doc:"Default: relevance when there is search text, name otherwise. rating is the average of your group, and a recipe without a rating counts as 0. lastMade is for your household, and a recipe that it never made comes before all others."`
		Order    string `query:"order" enum:"asc,desc" default:"asc" doc:"Not used by relevance and random"`
		Seed     string `query:"seed" maxLength:"64" doc:"Makes a random order repeatable. The cursor remembers it for the next pages."`
		Limit    int    `query:"limit" minimum:"1" maximum:"200" default:"50" doc:"Page size"`
		Cursor   string `query:"cursor" maxLength:"2048" doc:"nextCursor of the previous page. Send the same sort and order with it."`
	}
	type listOutput struct{ Body Page[RecipeSummaryOut] }
	type itemOutput struct{ Body RecipeOut }
	type createInput struct{ Body RecipeBody }
	type updateInput struct {
		ID   uuid.UUID `path:"id"`
		Body RecipeBody
	}
	type slugInput struct {
		Slug string `path:"slug" maxLength:"128"`
	}

	// item is a recipe with its marks.
	item := func(ctx context.Context, who recipes.Actor, what string, r recipes.Recipe) (*itemOutput, error) {
		out := &itemOutput{Body: recipeOut(r)}
		if err := h.withMarks(ctx, who, &out.Body.RecipeSummaryOut); err != nil {
			return nil, h.fail(ctx, what, err)
		}
		return out, nil
	}

	list := huma.Operation{
		OperationID: "list-recipes", Method: http.MethodGet, Path: "/api/v1/recipes",
		Summary: "List recipes", Description: "Lists the recipes of every household in your group.",
		Tags: tags, Security: signedIn, Errors: []int{http.StatusUnauthorized, http.StatusNotFound, http.StatusUnprocessableEntity},
	}
	huma.Register(a, list, func(ctx context.Context, in *listInput) (*listOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		where := in.Filter
		if in.Cookbook != "" {
			book, err := h.Cookbooks.Find(ctx, who, in.Cookbook)
			if err != nil {
				return nil, h.fail(ctx, "list recipes of a cookbook", err)
			}
			where = recipes.BothFilters(book.Filter, in.Filter)
		}
		p, err := h.Recipes.List(ctx, who, recipes.ListQuery{
			Q: in.Q, Filter: where, Sort: recipes.Sort(in.Sort), Descending: in.Order == "desc",
			Seed: in.Seed, Limit: in.Limit, Cursor: in.Cursor,
		})
		if err != nil {
			return nil, h.fail(ctx, "list recipes", err)
		}
		out := &listOutput{Body: Page[RecipeSummaryOut]{Items: make([]RecipeSummaryOut, 0, len(p.Items))}}
		marked := make([]*RecipeSummaryOut, len(p.Items))
		for i, s := range p.Items {
			out.Body.Items = append(out.Body.Items, recipeSummaryOut(s))
			marked[i] = &out.Body.Items[i]
		}
		if err := h.withMarks(ctx, who, marked...); err != nil {
			return nil, h.fail(ctx, "list recipes", err)
		}
		if p.NextCursor != "" {
			out.Body.NextCursor = &p.NextCursor
		}
		return out, nil
	})
	// The filter's field list comes from the code, so the docs cannot go stale.
	for _, param := range a.OpenAPI().Paths["/api/v1/recipes"].Get.Parameters {
		if param.Name == "filter" {
			param.Description = recipeFilterDoc + strings.Join(recipes.Fields.Fields(), ", ") + "."
		}
	}

	huma.Register(a, huma.Operation{
		OperationID: "create-recipe", Method: http.MethodPost, Path: "/api/v1/recipes",
		Summary: "Create a recipe", Description: "You own the new recipe, and it belongs to your household. Only name is required.",
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusCreated,
		Errors: []int{http.StatusUnauthorized, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *createInput) (*itemOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		input, err := in.Body.input()
		if err != nil {
			return nil, h.fail(ctx, "create recipe", err)
		}
		r, err := h.Recipes.Create(ctx, who, input)
		if err != nil {
			return nil, h.fail(ctx, "create recipe", err)
		}
		return item(ctx, who, "create recipe", r)
	})

	huma.Register(a, huma.Operation{
		OperationID: "get-recipe", Method: http.MethodGet, Path: "/api/v1/recipes/{id}",
		Summary: "Get a recipe", Tags: tags, Security: signedIn, Errors: readErrors,
	}, func(ctx context.Context, in *idPath) (*itemOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		r, err := h.Recipes.Get(ctx, who, in.ID)
		if err != nil {
			return nil, h.fail(ctx, "get recipe", err)
		}
		return item(ctx, who, "get recipe", r)
	})

	huma.Register(a, huma.Operation{
		OperationID: "get-recipe-by-slug", Method: http.MethodGet, Path: "/api/v1/recipes/slug/{slug}",
		Summary: "Get a recipe by its slug", Description: "A slug changes when the recipe's name changes. The id does not.",
		Tags: tags, Security: signedIn, Errors: readErrors,
	}, func(ctx context.Context, in *slugInput) (*itemOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		r, err := h.Recipes.GetBySlug(ctx, who, in.Slug)
		if err != nil {
			return nil, h.fail(ctx, "get recipe by slug", err)
		}
		return item(ctx, who, "get recipe by slug", r)
	})

	huma.Register(a, huma.Operation{
		OperationID: "update-recipe", Method: http.MethodPut, Path: "/api/v1/recipes/{id}",
		Summary: "Replace a recipe",
		Description: "The owner and admins can always edit. Other members of the group can edit a recipe that is not locked, " +
			"unless they are in another household and the recipe's household keeps its recipes to itself.",
		Tags: tags, Security: signedIn,
		Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *updateInput) (*itemOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		input, err := in.Body.input()
		if err != nil {
			return nil, h.fail(ctx, "update recipe", err)
		}
		r, err := h.Recipes.Update(ctx, who, in.ID, input)
		if err != nil {
			return nil, h.fail(ctx, "update recipe", err)
		}
		return item(ctx, who, "update recipe", r)
	})

	huma.Register(a, huma.Operation{
		OperationID: "delete-recipe", Method: http.MethodDelete, Path: "/api/v1/recipes/{id}",
		Summary: "Delete a recipe", Description: "Only the owner and admins can delete a recipe.",
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusNoContent,
		Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound},
	}, func(ctx context.Context, in *idPath) (*struct{}, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		if err := h.Recipes.Delete(ctx, who, in.ID); err != nil {
			return nil, h.fail(ctx, "delete recipe", err)
		}
		return nil, nil
	})
}
