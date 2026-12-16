package api

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/cookbooks"
	"github.com/goatcheese82/mealie/server/internal/integrations"
	"github.com/goatcheese82/mealie/server/internal/recipes"
)

// CookbookHouseholdOut is the household that a cookbook belongs to.
type CookbookHouseholdOut struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// CookbookOut is a cookbook.
type CookbookOut struct {
	ID          uuid.UUID            `json:"id"`
	Name        string               `json:"name"`
	Slug        string               `json:"slug" doc:"Follows the name. Unique in your group."`
	Description string               `json:"description"`
	Filter      string               `json:"filter" doc:"The recipes of the cookbook, as an expression in the filter language of the recipe list. Empty is all recipes."`
	Public      bool                 `json:"public" doc:"Puts the cookbook on the public pages of the group, when its household is not private"`
	Position    int                  `json:"position" doc:"The place among the cookbooks of its household"`
	Household   CookbookHouseholdOut `json:"household"`
	CanEdit     bool                 `json:"canEdit" doc:"True when the cookbook is of your household"`
	CreatedAt   time.Time            `json:"createdAt"`
	UpdatedAt   time.Time            `json:"updatedAt"`
}

// CookbooksOut is the cookbooks of a group.
type CookbooksOut struct {
	Items []CookbookOut `json:"items" nullable:"false"`
}

// CookbookBody is what a person writes for a cookbook.
type CookbookBody struct {
	Name        string `json:"name" minLength:"1" maxLength:"256"`
	Description string `json:"description,omitempty" maxLength:"2000"`
	Filter      string `json:"filter,omitempty" maxLength:"2000" doc:"Leave out for all recipes"`
	Public      bool   `json:"public,omitempty"`
}

func (b CookbookBody) input() cookbooks.Input {
	return cookbooks.Input{Name: b.Name, Description: b.Description, Filter: b.Filter, Public: b.Public}
}

func cookbookOut(c cookbooks.Cookbook, a recipes.Actor) CookbookOut {
	return CookbookOut{
		ID: c.ID, Name: c.Name, Slug: c.Slug, Description: c.Description, Filter: c.Filter, Public: c.IsPublic,
		Position: int(c.Position), Household: CookbookHouseholdOut{ID: c.HouseholdID, Name: c.HouseholdName},
		CanEdit: c.CanEdit(a), CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}
}

const cookbookDoc = `A cookbook is a name for a group of recipes, such as "Quick dinners". It has a filter and no list of its own: a recipe is in the cookbook when it passes the filter. So a new recipe with the right tag is in the cookbook at once. GET /api/v1/recipes?cookbook= gives the recipes.

A cookbook belongs to a household. Every person of the group can read it, and the persons of its household can change it. A household can have 100 cookbooks.`

func (h *handlers) registerCookbooks(a huma.API) {
	tags := []string{"Cookbooks"}
	errs := []int{http.StatusUnauthorized, http.StatusNotFound, http.StatusUnprocessableEntity}
	type bookOutput struct{ Body CookbookOut }
	type listOutput struct{ Body CookbooksOut }
	filterDoc := " The filter can use these fields: " + strings.Join(recipes.Fields.Fields(), ", ") + "."

	list := func(ctx context.Context, who recipes.Actor) (*listOutput, error) {
		books, err := h.Cookbooks.List(ctx, who)
		if err != nil {
			return nil, h.fail(ctx, "list cookbooks", err)
		}
		out := &listOutput{Body: CookbooksOut{Items: make([]CookbookOut, 0, len(books))}}
		for _, c := range books {
			out.Body.Items = append(out.Body.Items, cookbookOut(c, who))
		}
		return out, nil
	}
	answer := func(ctx context.Context, what string, who recipes.Actor, c cookbooks.Cookbook, err error) (*bookOutput, error) {
		if err != nil {
			return nil, h.fail(ctx, what, err)
		}
		return &bookOutput{Body: cookbookOut(c, who)}, nil
	}

	huma.Register(a, huma.Operation{
		OperationID: "list-cookbooks", Method: http.MethodGet, Path: "/api/v1/cookbooks",
		Summary:     "Cookbooks of your group",
		Description: cookbookDoc + "\n\nThe cookbooks of your household are first, in their order. Then the cookbooks of the other households come, by the name of the household.",
		Tags:        tags, Security: signedIn, Errors: []int{http.StatusUnauthorized},
	}, func(ctx context.Context, _ *struct{}) (*listOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		return list(ctx, who)
	})

	huma.Register(a, huma.Operation{
		OperationID: "create-cookbook", Method: http.MethodPost, Path: "/api/v1/cookbooks",
		Summary: "Make a cookbook", Description: cookbookDoc + filterDoc + "\n\nThe new cookbook belongs to your household and goes after its other cookbooks.",
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusCreated,
		Errors: []int{http.StatusUnauthorized, http.StatusConflict, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *struct{ Body CookbookBody }) (*bookOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		c, err := h.Cookbooks.Create(ctx, who, in.Body.input())
		if err == nil {
			h.emit(ctx, integrations.CookbookCreated, c.Name, cookbookPath(c.Slug))
		}
		return answer(ctx, "create cookbook", who, c, err)
	})

	huma.Register(a, huma.Operation{
		OperationID: "order-cookbooks", Method: http.MethodPut, Path: "/api/v1/cookbooks/order",
		Summary:     "Put the cookbooks of your household in a new order",
		Description: "The cookbooks in ids come first, in that order. The cookbooks of your household that ids does not name stay after them, as they were. The answer is 404 when ids has a cookbook that is not of your household. The answer is the cookbooks of your group.",
		Tags:        tags, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, in *struct {
		Body struct {
			IDs []uuid.UUID `json:"ids" maxItems:"100" doc:"Cookbooks of your household"`
		}
	}) (*listOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		if err := h.Cookbooks.Order(ctx, who, in.Body.IDs); err != nil {
			return nil, h.fail(ctx, "order cookbooks", err)
		}
		return list(ctx, who)
	})

	huma.Register(a, huma.Operation{
		OperationID: "get-cookbook", Method: http.MethodGet, Path: "/api/v1/cookbooks/{id}",
		Summary: "A cookbook", Description: cookbookDoc, Tags: tags, Security: signedIn, Errors: readErrors,
	}, func(ctx context.Context, in *idPath) (*bookOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		c, err := h.Cookbooks.Get(ctx, who, in.ID)
		return answer(ctx, "get cookbook", who, c, err)
	})

	huma.Register(a, huma.Operation{
		OperationID: "get-cookbook-by-slug", Method: http.MethodGet, Path: "/api/v1/cookbooks/slug/{slug}",
		Summary: "A cookbook by its slug", Description: "A slug changes when the name of the cookbook changes. The id does not.",
		Tags: tags, Security: signedIn, Errors: readErrors,
	}, func(ctx context.Context, in *struct {
		Slug string `path:"slug" maxLength:"128"`
	}) (*bookOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		c, err := h.Cookbooks.GetBySlug(ctx, who, in.Slug)
		return answer(ctx, "get cookbook by slug", who, c, err)
	})

	huma.Register(a, huma.Operation{
		OperationID: "update-cookbook", Method: http.MethodPut, Path: "/api/v1/cookbooks/{id}",
		Summary:     "Change a cookbook",
		Description: "Send all fields: a field that is absent becomes empty. The slug follows the name. The answer is 404 for a cookbook of another household." + filterDoc,
		Tags:        tags, Security: signedIn, Errors: errs,
	}, func(ctx context.Context, in *struct {
		ID   uuid.UUID `path:"id"`
		Body CookbookBody
	}) (*bookOutput, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		c, err := h.Cookbooks.Update(ctx, who, in.ID, in.Body.input())
		if err == nil {
			h.emit(ctx, integrations.CookbookUpdated, c.Name, cookbookPath(c.Slug))
		}
		return answer(ctx, "update cookbook", who, c, err)
	})

	huma.Register(a, huma.Operation{
		OperationID: "delete-cookbook", Method: http.MethodDelete, Path: "/api/v1/cookbooks/{id}",
		Summary: "Delete a cookbook", Description: "The recipes stay. The answer is 404 for a cookbook of another household.",
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusNoContent, Errors: readErrors,
	}, func(ctx context.Context, in *idPath) (*struct{}, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		old, err := h.Cookbooks.Get(ctx, who, in.ID)
		if err != nil {
			return nil, h.fail(ctx, "delete cookbook", err)
		}
		if err := h.Cookbooks.Delete(ctx, who, in.ID); err != nil {
			return nil, h.fail(ctx, "delete cookbook", err)
		}
		h.emit(ctx, integrations.CookbookDeleted, old.Name, "")
		return nil, nil
	})
}

// cookbookPath is the page of a cookbook in the web app.
func cookbookPath(slug string) string { return "/recipes?cookbook=" + url.QueryEscape(slug) }
