package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/auth"
	"github.com/goatcheese82/mealie/server/internal/catalog"
	"github.com/goatcheese82/mealie/server/internal/integrations"
	"github.com/goatcheese82/mealie/server/internal/seed"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// Page is one page of a list. Send nextCursor as the cursor parameter to get
// the next page. The last page has no nextCursor.
type Page[T any] struct {
	Items      []T     `json:"items" nullable:"false"`
	NextCursor *string `json:"nextCursor,omitempty" doc:"Cursor of the next page. Absent on the last page."`
}

// ListParams are the query parameters every list takes.
type ListParams struct {
	Q      string `query:"q" maxLength:"100" doc:"Search text. Results that match best come first."`
	Limit  int    `query:"limit" minimum:"1" maximum:"200" default:"50" doc:"Page size"`
	Cursor string `query:"cursor" maxLength:"1024" doc:"nextCursor of the previous page"`
}

func (p ListParams) query() catalog.PageQuery {
	return catalog.PageQuery{Q: p.Q, Limit: p.Limit, Cursor: p.Cursor}
}

func pageOut[S, T any](p catalog.Page[S], conv func(S) T) Page[T] {
	out := Page[T]{Items: make([]T, 0, len(p.Items))}
	for _, item := range p.Items {
		out.Items = append(out.Items, conv(item))
	}
	if p.NextCursor != "" {
		out.NextCursor = &p.NextCursor
	}
	return out
}

func scopeOf(p auth.Principal) catalog.Scope {
	return catalog.Scope{GroupID: p.User.GroupID, HouseholdID: p.User.HouseholdID}
}

func canOrganize(u store.User) bool { return u.IsAdmin || u.CanOrganize }

// member returns the scope of any signed-in user.
func member(ctx context.Context) (catalog.Scope, error) {
	p, err := principal(ctx)
	if err != nil {
		return catalog.Scope{}, err
	}
	return scopeOf(p), nil
}

// organizer returns the scope of a signed-in user who may edit reference data.
func organizer(ctx context.Context) (catalog.Scope, error) {
	p, err := signedInWith(ctx, canOrganize)
	if err != nil {
		return catalog.Scope{}, err
	}
	return scopeOf(p), nil
}

var (
	readErrors  = []int{http.StatusUnauthorized, http.StatusNotFound}
	writeErrors = []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity}
)

const organizeNote = "Needs the organize permission."

// OrganizerOut is a tag or category.
type OrganizerOut struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Slug        string    `json:"slug"`
	RecipeCount int64     `json:"recipeCount" doc:"Recipes in the group that use it"`
}

// ToolOut is a kitchen tool.
type ToolOut struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Slug   string    `json:"slug"`
	OnHand bool      `json:"onHand" doc:"True when your household has this tool"`
	// RecipeCount is the number of recipes that need the tool.
	RecipeCount int64 `json:"recipeCount" doc:"Recipes in the group that use it"`
}

// LabelOut is a label for foods and shopping list items.
type LabelOut struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Color string    `json:"color" doc:"Hex color, for example #959595"`
}

// UnitOut is a unit of measure.
type UnitOut struct {
	ID                 uuid.UUID `json:"id"`
	Name               string    `json:"name"`
	PluralName         string    `json:"pluralName"`
	Description        string    `json:"description"`
	Abbreviation       string    `json:"abbreviation"`
	PluralAbbreviation string    `json:"pluralAbbreviation"`
	UseAbbreviation    bool      `json:"useAbbreviation" doc:"Show the abbreviation in ingredient lists"`
	Fraction           bool      `json:"fraction" doc:"Show quantities as fractions and not decimals"`
	Aliases            []string  `json:"aliases" nullable:"false" doc:"Other names the ingredient parser accepts"`
	StandardQuantity   *float64  `json:"standardQuantity,omitempty" doc:"One of this unit equals this many of standardUnit"`
	StandardUnit       *string   `json:"standardUnit,omitempty" enum:"fluid_ounce,cup,ounce,pound,milliliter,liter,gram,kilogram"`
	UpdatedAt          time.Time `json:"updatedAt"`
}

// FoodOut is a food.
type FoodOut struct {
	ID          uuid.UUID      `json:"id"`
	Name        string         `json:"name"`
	PluralName  string         `json:"pluralName"`
	Description string         `json:"description"`
	LabelID     *uuid.UUID     `json:"labelId,omitempty"`
	Aliases     []string       `json:"aliases" nullable:"false" doc:"Other names the ingredient parser accepts"`
	Extras      map[string]any `json:"extras" doc:"Free-form data for integrations"`
	OnHand      bool           `json:"onHand" doc:"True when your household has this food"`
	// Substitutions hold in every recipe that uses the food.
	Substitutions []SubstitutionOut `json:"substitutions" nullable:"false" doc:"What can be used in place of this food, in every recipe"`
	UpdatedAt     time.Time         `json:"updatedAt"`
}

// SubstituteFoodOut names the food of a substitution.
type SubstituteFoodOut struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	PluralName string    `json:"pluralName"`
}

// SubstitutionOut is something that can be used in place of a food.
type SubstitutionOut struct {
	Food *SubstituteFoodOut `json:"food,omitempty" doc:"The food to use instead. Absent when the substitution is only a note."`
	Note string             `json:"note" doc:"How to substitute, for example an amount"`
}

// SubstitutionBody is a substitution to save. It needs foodId, note or both.
type SubstitutionBody struct {
	FoodID *uuid.UUID `json:"foodId,omitempty" doc:"The food to use instead"`
	Note   string     `json:"note,omitempty" maxLength:"512" doc:"How to substitute, for example an amount"`
}

func substitutionsOut(in []catalog.Substitution) []SubstitutionOut {
	out := make([]SubstitutionOut, 0, len(in))
	for _, s := range in {
		o := SubstitutionOut{Note: s.Note}
		if s.FoodID != nil {
			o.Food = &SubstituteFoodOut{ID: *s.FoodID, Name: s.FoodName, PluralName: s.FoodPluralName}
		}
		out = append(out, o)
	}
	return out
}

func substitutionInputs(in []SubstitutionBody) ([]catalog.SubstitutionInput, error) {
	out := make([]catalog.SubstitutionInput, 0, len(in))
	for _, s := range in {
		if s.FoodID == nil && strings.TrimSpace(s.Note) == "" {
			return nil, huma.Error422UnprocessableEntity("A substitution needs a food or a note.")
		}
		out = append(out, catalog.SubstitutionInput{FoodID: s.FoodID, Note: s.Note})
	}
	return out, nil
}

func organizerOut(o catalog.Organizer) OrganizerOut {
	return OrganizerOut{ID: o.ID, Name: o.Name, Slug: o.Slug, RecipeCount: o.RecipeCount}
}

func toolOut(t catalog.Tool) ToolOut {
	return ToolOut{ID: t.ID, Name: t.Name, Slug: t.Slug, OnHand: t.OnHand, RecipeCount: t.RecipeCount}
}

func labelOut(l store.Label) LabelOut { return LabelOut{ID: l.ID, Name: l.Name, Color: l.Color} }

func unitOut(u store.Unit) UnitOut {
	return UnitOut{
		ID: u.ID, Name: u.Name, PluralName: u.PluralName, Description: u.Description,
		Abbreviation: u.Abbreviation, PluralAbbreviation: u.PluralAbbreviation,
		UseAbbreviation: u.UseAbbreviation, Fraction: u.Fraction, Aliases: orEmpty(u.Aliases),
		StandardQuantity: u.StandardQuantity, StandardUnit: u.StandardUnit, UpdatedAt: u.UpdatedAt,
	}
}

func foodOut(f catalog.Food) FoodOut {
	extras := map[string]any{}
	_ = json.Unmarshal(f.Extras, &extras)
	return FoodOut{
		ID: f.ID, Name: f.Name, PluralName: f.PluralName, Description: f.Description, LabelID: f.LabelID,
		Aliases: orEmpty(f.Aliases), Extras: extras, OnHand: f.OnHand,
		Substitutions: substitutionsOut(f.Substitutions), UpdatedAt: f.UpdatedAt,
	}
}

// orEmpty makes a nil slice empty, so JSON never has null for a list.
func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

type nameBody struct {
	Name string `json:"name" minLength:"1" maxLength:"128"`
}

type onHandInput struct {
	ID   uuid.UUID `path:"id"`
	Body struct {
		OnHand bool `json:"onHand"`
	}
}

func (h *handlers) registerCatalog(a huma.API) {
	h.registerOrganizers(a, catalog.Tags, "tag", "tags", "Tags")
	h.registerOrganizers(a, catalog.Categories, "category", "categories", "Categories")
	h.registerTools(a)
	h.registerLabels(a)
	h.registerUnits(a)
	h.registerFoods(a)
	h.registerSeeds(a)
}

// registerOrganizers adds the five operations of tags or categories.
func (h *handlers) registerOrganizers(a huma.API, kind catalog.Kind, one, many, tag string) {
	// The events of the notifiers.
	created, updated, deleted := integrations.TagCreated, integrations.TagUpdated, integrations.TagDeleted
	if kind == catalog.Categories {
		created, updated, deleted = integrations.CategoryCreated, integrations.CategoryUpdated, integrations.CategoryDeleted
	}
	base := "/api/v1/" + many
	tags := []string{tag}
	type listInput struct{ ListParams }
	type listOutput struct{ Body Page[OrganizerOut] }
	type itemOutput struct{ Body OrganizerOut }
	type createInput struct{ Body nameBody }
	type updateInput struct {
		ID   uuid.UUID `path:"id"`
		Body nameBody
	}

	huma.Register(a, huma.Operation{
		OperationID: "list-" + many, Method: http.MethodGet, Path: base,
		Summary: "List " + many, Tags: tags, Security: signedIn, Errors: []int{http.StatusUnauthorized, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *listInput) (*listOutput, error) {
		sc, err := member(ctx)
		if err != nil {
			return nil, err
		}
		p, err := h.Catalog.ListOrganizers(ctx, kind, sc, in.query())
		if err != nil {
			return nil, h.fail(ctx, "list "+many, err)
		}
		return &listOutput{Body: pageOut(p, organizerOut)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "create-" + one, Method: http.MethodPost, Path: base,
		Summary: "Create a " + one, Description: organizeNote, Tags: tags, Security: signedIn,
		DefaultStatus: http.StatusCreated, Errors: writeErrors,
	}, func(ctx context.Context, in *createInput) (*itemOutput, error) {
		sc, err := organizer(ctx)
		if err != nil {
			return nil, err
		}
		o, err := h.Catalog.CreateOrganizer(ctx, kind, sc, in.Body.Name)
		if err != nil {
			return nil, h.fail(ctx, "create "+one, err)
		}
		h.emit(ctx, created, o.Name, "")
		return &itemOutput{Body: organizerOut(o)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "get-" + one, Method: http.MethodGet, Path: base + "/{id}",
		Summary: "Get a " + one, Tags: tags, Security: signedIn, Errors: readErrors,
	}, func(ctx context.Context, in *idPath) (*itemOutput, error) {
		sc, err := member(ctx)
		if err != nil {
			return nil, err
		}
		o, err := h.Catalog.GetOrganizer(ctx, kind, sc, in.ID)
		if err != nil {
			return nil, h.fail(ctx, "get "+one, err)
		}
		return &itemOutput{Body: organizerOut(o)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "update-" + one, Method: http.MethodPut, Path: base + "/{id}",
		Summary: "Rename a " + one, Description: organizeNote, Tags: tags, Security: signedIn, Errors: writeErrors,
	}, func(ctx context.Context, in *updateInput) (*itemOutput, error) {
		sc, err := organizer(ctx)
		if err != nil {
			return nil, err
		}
		o, err := h.Catalog.UpdateOrganizer(ctx, kind, sc, in.ID, in.Body.Name)
		if err != nil {
			return nil, h.fail(ctx, "update "+one, err)
		}
		h.emit(ctx, updated, o.Name, "")
		return &itemOutput{Body: organizerOut(o)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "delete-" + one, Method: http.MethodDelete, Path: base + "/{id}",
		Summary: "Delete a " + one, Description: organizeNote, Tags: tags, Security: signedIn,
		DefaultStatus: http.StatusNoContent, Errors: writeErrors,
	}, func(ctx context.Context, in *idPath) (*struct{}, error) {
		sc, err := organizer(ctx)
		if err != nil {
			return nil, err
		}
		old, err := h.Catalog.GetOrganizer(ctx, kind, sc, in.ID)
		if err != nil {
			return nil, h.fail(ctx, "delete "+one, err)
		}
		if err := h.Catalog.DeleteOrganizer(ctx, kind, sc, in.ID); err != nil {
			return nil, h.fail(ctx, "delete "+one, err)
		}
		h.emit(ctx, deleted, old.Name, "")
		return nil, nil
	})
}

func (h *handlers) registerTools(a huma.API) {
	tags := []string{"Tools"}
	type listInput struct{ ListParams }
	type listOutput struct{ Body Page[ToolOut] }
	type itemOutput struct{ Body ToolOut }
	type createInput struct{ Body nameBody }
	type updateInput struct {
		ID   uuid.UUID `path:"id"`
		Body nameBody
	}

	huma.Register(a, huma.Operation{
		OperationID: "list-tools", Method: http.MethodGet, Path: "/api/v1/tools",
		Summary: "List tools", Tags: tags, Security: signedIn, Errors: []int{http.StatusUnauthorized, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *listInput) (*listOutput, error) {
		sc, err := member(ctx)
		if err != nil {
			return nil, err
		}
		p, err := h.Catalog.ListTools(ctx, sc, in.query())
		if err != nil {
			return nil, h.fail(ctx, "list tools", err)
		}
		return &listOutput{Body: pageOut(p, toolOut)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "create-tool", Method: http.MethodPost, Path: "/api/v1/tools",
		Summary: "Create a tool", Description: organizeNote, Tags: tags, Security: signedIn,
		DefaultStatus: http.StatusCreated, Errors: writeErrors,
	}, func(ctx context.Context, in *createInput) (*itemOutput, error) {
		sc, err := organizer(ctx)
		if err != nil {
			return nil, err
		}
		o, err := h.Catalog.CreateOrganizer(ctx, catalog.Tools, sc, in.Body.Name)
		if err != nil {
			return nil, h.fail(ctx, "create tool", err)
		}
		return &itemOutput{Body: toolOut(catalog.Tool{Organizer: o})}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "get-tool", Method: http.MethodGet, Path: "/api/v1/tools/{id}",
		Summary: "Get a tool", Tags: tags, Security: signedIn, Errors: readErrors,
	}, func(ctx context.Context, in *idPath) (*itemOutput, error) {
		sc, err := member(ctx)
		if err != nil {
			return nil, err
		}
		t, err := h.Catalog.GetTool(ctx, sc, in.ID)
		if err != nil {
			return nil, h.fail(ctx, "get tool", err)
		}
		return &itemOutput{Body: toolOut(t)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "update-tool", Method: http.MethodPut, Path: "/api/v1/tools/{id}",
		Summary: "Rename a tool", Description: organizeNote, Tags: tags, Security: signedIn, Errors: writeErrors,
	}, func(ctx context.Context, in *updateInput) (*itemOutput, error) {
		sc, err := organizer(ctx)
		if err != nil {
			return nil, err
		}
		if _, err := h.Catalog.UpdateOrganizer(ctx, catalog.Tools, sc, in.ID, in.Body.Name); err != nil {
			return nil, h.fail(ctx, "update tool", err)
		}
		t, err := h.Catalog.GetTool(ctx, sc, in.ID)
		if err != nil {
			return nil, h.fail(ctx, "update tool", err)
		}
		return &itemOutput{Body: toolOut(t)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "delete-tool", Method: http.MethodDelete, Path: "/api/v1/tools/{id}",
		Summary: "Delete a tool", Description: organizeNote, Tags: tags, Security: signedIn,
		DefaultStatus: http.StatusNoContent, Errors: writeErrors,
	}, func(ctx context.Context, in *idPath) (*struct{}, error) {
		sc, err := organizer(ctx)
		if err != nil {
			return nil, err
		}
		if err := h.Catalog.DeleteOrganizer(ctx, catalog.Tools, sc, in.ID); err != nil {
			return nil, h.fail(ctx, "delete tool", err)
		}
		return nil, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "set-tool-on-hand", Method: http.MethodPut, Path: "/api/v1/tools/{id}/on-hand",
		Summary: "Say whether your household has a tool", Tags: tags, Security: signedIn, Errors: readErrors,
	}, func(ctx context.Context, in *onHandInput) (*itemOutput, error) {
		sc, err := member(ctx)
		if err != nil {
			return nil, err
		}
		t, err := h.Catalog.SetToolOnHand(ctx, sc, in.ID, in.Body.OnHand)
		if err != nil {
			return nil, h.fail(ctx, "set tool on hand", err)
		}
		return &itemOutput{Body: toolOut(t)}, nil
	})
}

func (h *handlers) registerLabels(a huma.API) {
	tags := []string{"Labels"}
	type labelBody struct {
		Name  string `json:"name" minLength:"1" maxLength:"128"`
		Color string `json:"color,omitempty" pattern:"^#[0-9A-Fa-f]{6}$" doc:"Hex color. Leave out for the default grey."`
	}
	type listInput struct{ ListParams }
	type listOutput struct{ Body Page[LabelOut] }
	type itemOutput struct{ Body LabelOut }
	type createInput struct{ Body labelBody }
	type updateInput struct {
		ID   uuid.UUID `path:"id"`
		Body labelBody
	}

	huma.Register(a, huma.Operation{
		OperationID: "list-labels", Method: http.MethodGet, Path: "/api/v1/labels",
		Summary: "List labels", Tags: tags, Security: signedIn, Errors: []int{http.StatusUnauthorized, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *listInput) (*listOutput, error) {
		sc, err := member(ctx)
		if err != nil {
			return nil, err
		}
		p, err := h.Catalog.ListLabels(ctx, sc, in.query())
		if err != nil {
			return nil, h.fail(ctx, "list labels", err)
		}
		return &listOutput{Body: pageOut(p, labelOut)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "create-label", Method: http.MethodPost, Path: "/api/v1/labels",
		Summary: "Create a label", Description: organizeNote, Tags: tags, Security: signedIn,
		DefaultStatus: http.StatusCreated, Errors: writeErrors,
	}, func(ctx context.Context, in *createInput) (*itemOutput, error) {
		sc, err := organizer(ctx)
		if err != nil {
			return nil, err
		}
		l, err := h.Catalog.CreateLabel(ctx, sc, in.Body.Name, in.Body.Color)
		if err != nil {
			return nil, h.fail(ctx, "create label", err)
		}
		h.emit(ctx, integrations.LabelCreated, l.Name, "")
		return &itemOutput{Body: labelOut(l)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "get-label", Method: http.MethodGet, Path: "/api/v1/labels/{id}",
		Summary: "Get a label", Tags: tags, Security: signedIn, Errors: readErrors,
	}, func(ctx context.Context, in *idPath) (*itemOutput, error) {
		sc, err := member(ctx)
		if err != nil {
			return nil, err
		}
		l, err := h.Catalog.GetLabel(ctx, sc, in.ID)
		if err != nil {
			return nil, h.fail(ctx, "get label", err)
		}
		return &itemOutput{Body: labelOut(l)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "update-label", Method: http.MethodPut, Path: "/api/v1/labels/{id}",
		Summary: "Update a label", Description: organizeNote, Tags: tags, Security: signedIn, Errors: writeErrors,
	}, func(ctx context.Context, in *updateInput) (*itemOutput, error) {
		sc, err := organizer(ctx)
		if err != nil {
			return nil, err
		}
		l, err := h.Catalog.UpdateLabel(ctx, sc, in.ID, in.Body.Name, in.Body.Color)
		if err != nil {
			return nil, h.fail(ctx, "update label", err)
		}
		h.emit(ctx, integrations.LabelUpdated, l.Name, "")
		return &itemOutput{Body: labelOut(l)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "delete-label", Method: http.MethodDelete, Path: "/api/v1/labels/{id}",
		Summary: "Delete a label", Description: organizeNote + " Foods that had the label keep no label.",
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusNoContent, Errors: writeErrors,
	}, func(ctx context.Context, in *idPath) (*struct{}, error) {
		sc, err := organizer(ctx)
		if err != nil {
			return nil, err
		}
		old, err := h.Catalog.GetLabel(ctx, sc, in.ID)
		if err != nil {
			return nil, h.fail(ctx, "delete label", err)
		}
		if err := h.Catalog.DeleteLabel(ctx, sc, in.ID); err != nil {
			return nil, h.fail(ctx, "delete label", err)
		}
		h.emit(ctx, integrations.LabelDeleted, old.Name, "")
		return nil, nil
	})
}

// UnitBody is the request body to create or replace a unit.
type UnitBody struct {
	Name               string   `json:"name" minLength:"1" maxLength:"128"`
	PluralName         string   `json:"pluralName,omitempty" maxLength:"128"`
	Description        string   `json:"description,omitempty" maxLength:"1024"`
	Abbreviation       string   `json:"abbreviation,omitempty" maxLength:"32"`
	PluralAbbreviation string   `json:"pluralAbbreviation,omitempty" maxLength:"32"`
	UseAbbreviation    bool     `json:"useAbbreviation,omitempty"`
	Fraction           *bool    `json:"fraction,omitempty" doc:"Defaults to true"`
	Aliases            []string `json:"aliases,omitempty" maxItems:"50"`
	StandardQuantity   *float64 `json:"standardQuantity,omitempty" exclusiveMinimum:"0" doc:"Set together with standardUnit. On create, a unit with a known name gets its standard measure when both are left out."`
	StandardUnit       *string  `json:"standardUnit,omitempty" enum:"fluid_ounce,cup,ounce,pound,milliliter,liter,gram,kilogram"`
}

func (b UnitBody) input() (catalog.UnitInput, error) {
	if (b.StandardQuantity == nil) != (b.StandardUnit == nil) {
		return catalog.UnitInput{}, huma.Error422UnprocessableEntity("Set standardQuantity and standardUnit together, or leave both out.")
	}
	fraction := true
	if b.Fraction != nil {
		fraction = *b.Fraction
	}
	return catalog.UnitInput{
		Name: b.Name, PluralName: b.PluralName, Description: b.Description,
		Abbreviation: b.Abbreviation, PluralAbbreviation: b.PluralAbbreviation,
		UseAbbreviation: b.UseAbbreviation, Fraction: fraction, Aliases: b.Aliases,
		StandardQuantity: b.StandardQuantity, StandardUnit: b.StandardUnit,
	}, nil
}

func (h *handlers) registerUnits(a huma.API) {
	tags := []string{"Units"}
	type listInput struct{ ListParams }
	type listOutput struct{ Body Page[UnitOut] }
	type itemOutput struct{ Body UnitOut }
	type createInput struct{ Body UnitBody }
	type updateInput struct {
		ID   uuid.UUID `path:"id"`
		Body UnitBody
	}

	huma.Register(a, huma.Operation{
		OperationID: "list-units", Method: http.MethodGet, Path: "/api/v1/units",
		Summary: "List units", Description: "Search looks at names, abbreviations and aliases.",
		Tags: tags, Security: signedIn, Errors: []int{http.StatusUnauthorized, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *listInput) (*listOutput, error) {
		sc, err := member(ctx)
		if err != nil {
			return nil, err
		}
		p, err := h.Catalog.ListUnits(ctx, sc, in.query())
		if err != nil {
			return nil, h.fail(ctx, "list units", err)
		}
		return &listOutput{Body: pageOut(p, unitOut)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "create-unit", Method: http.MethodPost, Path: "/api/v1/units",
		Summary: "Create a unit", Description: organizeNote, Tags: tags, Security: signedIn,
		DefaultStatus: http.StatusCreated, Errors: writeErrors,
	}, func(ctx context.Context, in *createInput) (*itemOutput, error) {
		sc, err := organizer(ctx)
		if err != nil {
			return nil, err
		}
		input, err := in.Body.input()
		if err != nil {
			return nil, err
		}
		u, err := h.Catalog.CreateUnit(ctx, sc, input)
		if err != nil {
			return nil, h.fail(ctx, "create unit", err)
		}
		return &itemOutput{Body: unitOut(u)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "get-unit", Method: http.MethodGet, Path: "/api/v1/units/{id}",
		Summary: "Get a unit", Tags: tags, Security: signedIn, Errors: readErrors,
	}, func(ctx context.Context, in *idPath) (*itemOutput, error) {
		sc, err := member(ctx)
		if err != nil {
			return nil, err
		}
		u, err := h.Catalog.GetUnit(ctx, sc, in.ID)
		if err != nil {
			return nil, h.fail(ctx, "get unit", err)
		}
		return &itemOutput{Body: unitOut(u)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "update-unit", Method: http.MethodPut, Path: "/api/v1/units/{id}",
		Summary: "Replace a unit", Description: organizeNote, Tags: tags, Security: signedIn, Errors: writeErrors,
	}, func(ctx context.Context, in *updateInput) (*itemOutput, error) {
		sc, err := organizer(ctx)
		if err != nil {
			return nil, err
		}
		input, err := in.Body.input()
		if err != nil {
			return nil, err
		}
		u, err := h.Catalog.UpdateUnit(ctx, sc, in.ID, input)
		if err != nil {
			return nil, h.fail(ctx, "update unit", err)
		}
		return &itemOutput{Body: unitOut(u)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "delete-unit", Method: http.MethodDelete, Path: "/api/v1/units/{id}",
		Summary: "Delete a unit", Description: organizeNote, Tags: tags, Security: signedIn,
		DefaultStatus: http.StatusNoContent, Errors: writeErrors,
	}, func(ctx context.Context, in *idPath) (*struct{}, error) {
		sc, err := organizer(ctx)
		if err != nil {
			return nil, err
		}
		if err := h.Catalog.DeleteUnit(ctx, sc, in.ID); err != nil {
			return nil, h.fail(ctx, "delete unit", err)
		}
		return nil, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "merge-unit", Method: http.MethodPost, Path: "/api/v1/units/{id}/merge",
		Summary: "Merge a unit into another unit",
		Description: organizeNote + " Recipe lines move to the unit that stays. " +
			"The names and abbreviations of the merged unit become aliases of the unit that stays. Then the merged unit is deleted. You cannot undo a merge.",
		Tags: tags, Security: signedIn, Errors: writeErrors,
	}, func(ctx context.Context, in *mergeInput) (*itemOutput, error) {
		sc, err := organizer(ctx)
		if err != nil {
			return nil, err
		}
		u, err := h.Catalog.MergeUnits(ctx, sc, in.ID, in.Body.IntoID)
		if err != nil {
			return nil, h.fail(ctx, "merge unit", err)
		}
		return &itemOutput{Body: unitOut(u)}, nil
	})
}

// FoodBody is the request body to create or replace a food.
type FoodBody struct {
	Name        string         `json:"name" minLength:"1" maxLength:"128"`
	PluralName  string         `json:"pluralName,omitempty" maxLength:"128"`
	Description string         `json:"description,omitempty" maxLength:"1024"`
	LabelID     *uuid.UUID     `json:"labelId,omitempty"`
	Aliases     []string       `json:"aliases,omitempty" maxItems:"50"`
	Extras      map[string]any `json:"extras,omitempty"`
	// Substitutions replaces the list the food had.
	Substitutions []SubstitutionBody `json:"substitutions,omitempty" maxItems:"50" doc:"What can be used in place of this food, in every recipe. A food named twice is saved one time."`
}

func (b FoodBody) input() (catalog.FoodInput, error) {
	subs, err := substitutionInputs(b.Substitutions)
	if err != nil {
		return catalog.FoodInput{}, err
	}
	return catalog.FoodInput{
		Name: b.Name, PluralName: b.PluralName, Description: b.Description,
		LabelID: b.LabelID, Aliases: b.Aliases, Extras: b.Extras, Substitutions: subs,
	}, nil
}

// mergeInput names the item that takes over the item in the path.
type mergeInput struct {
	ID   uuid.UUID `path:"id" doc:"The item that goes away"`
	Body struct {
		IntoID uuid.UUID `json:"intoId" doc:"The item that stays"`
	}
}

func (h *handlers) registerFoods(a huma.API) {
	tags := []string{"Foods"}
	type listInput struct {
		ListParams
		LabelID string `query:"labelId" format:"uuid" doc:"Only foods with this label"`
	}
	type listOutput struct{ Body Page[FoodOut] }
	type itemOutput struct{ Body FoodOut }
	type createInput struct{ Body FoodBody }
	type updateInput struct {
		ID   uuid.UUID `path:"id"`
		Body FoodBody
	}

	huma.Register(a, huma.Operation{
		OperationID: "list-foods", Method: http.MethodGet, Path: "/api/v1/foods",
		Summary: "List foods", Description: "Search looks at names, plural names and aliases.",
		Tags: tags, Security: signedIn, Errors: []int{http.StatusUnauthorized, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *listInput) (*listOutput, error) {
		sc, err := member(ctx)
		if err != nil {
			return nil, err
		}
		var filter catalog.FoodFilter
		if in.LabelID != "" {
			id, err := uuid.Parse(in.LabelID)
			if err != nil {
				return nil, huma.Error422UnprocessableEntity("labelId is not a UUID.")
			}
			filter.LabelID = &id
		}
		p, err := h.Catalog.ListFoods(ctx, sc, in.query(), filter)
		if err != nil {
			return nil, h.fail(ctx, "list foods", err)
		}
		return &listOutput{Body: pageOut(p, foodOut)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "create-food", Method: http.MethodPost, Path: "/api/v1/foods",
		Summary: "Create a food", Description: organizeNote, Tags: tags, Security: signedIn,
		DefaultStatus: http.StatusCreated, Errors: writeErrors,
	}, func(ctx context.Context, in *createInput) (*itemOutput, error) {
		sc, err := organizer(ctx)
		if err != nil {
			return nil, err
		}
		input, err := in.Body.input()
		if err != nil {
			return nil, err
		}
		f, err := h.Catalog.CreateFood(ctx, sc, input)
		if err != nil {
			return nil, h.fail(ctx, "create food", err)
		}
		return &itemOutput{Body: foodOut(f)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "get-food", Method: http.MethodGet, Path: "/api/v1/foods/{id}",
		Summary: "Get a food", Tags: tags, Security: signedIn, Errors: readErrors,
	}, func(ctx context.Context, in *idPath) (*itemOutput, error) {
		sc, err := member(ctx)
		if err != nil {
			return nil, err
		}
		f, err := h.Catalog.GetFood(ctx, sc, in.ID)
		if err != nil {
			return nil, h.fail(ctx, "get food", err)
		}
		return &itemOutput{Body: foodOut(f)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "update-food", Method: http.MethodPut, Path: "/api/v1/foods/{id}",
		Summary: "Replace a food", Description: organizeNote, Tags: tags, Security: signedIn, Errors: writeErrors,
	}, func(ctx context.Context, in *updateInput) (*itemOutput, error) {
		sc, err := organizer(ctx)
		if err != nil {
			return nil, err
		}
		input, err := in.Body.input()
		if err != nil {
			return nil, err
		}
		f, err := h.Catalog.UpdateFood(ctx, sc, in.ID, input)
		if err != nil {
			return nil, h.fail(ctx, "update food", err)
		}
		return &itemOutput{Body: foodOut(f)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "delete-food", Method: http.MethodDelete, Path: "/api/v1/foods/{id}",
		Summary: "Delete a food", Description: organizeNote, Tags: tags, Security: signedIn,
		DefaultStatus: http.StatusNoContent, Errors: writeErrors,
	}, func(ctx context.Context, in *idPath) (*struct{}, error) {
		sc, err := organizer(ctx)
		if err != nil {
			return nil, err
		}
		if err := h.Catalog.DeleteFood(ctx, sc, in.ID); err != nil {
			return nil, h.fail(ctx, "delete food", err)
		}
		return nil, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "set-food-on-hand", Method: http.MethodPut, Path: "/api/v1/foods/{id}/on-hand",
		Summary: "Say whether your household has a food", Tags: tags, Security: signedIn, Errors: readErrors,
	}, func(ctx context.Context, in *onHandInput) (*itemOutput, error) {
		sc, err := member(ctx)
		if err != nil {
			return nil, err
		}
		f, err := h.Catalog.SetFoodOnHand(ctx, sc, in.ID, in.Body.OnHand)
		if err != nil {
			return nil, h.fail(ctx, "set food on hand", err)
		}
		return &itemOutput{Body: foodOut(f)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "merge-food", Method: http.MethodPost, Path: "/api/v1/foods/{id}/merge",
		Summary: "Merge a food into another food",
		Description: organizeNote + " Recipe lines, on-hand marks and substitutions move to the food that stays. " +
			"The names of the merged food become aliases of the food that stays. Then the merged food is deleted. You cannot undo a merge.",
		Tags: tags, Security: signedIn, Errors: writeErrors,
	}, func(ctx context.Context, in *mergeInput) (*itemOutput, error) {
		sc, err := organizer(ctx)
		if err != nil {
			return nil, err
		}
		f, err := h.Catalog.MergeFoods(ctx, sc, in.ID, in.Body.IntoID)
		if err != nil {
			return nil, h.fail(ctx, "merge food", err)
		}
		return &itemOutput{Body: foodOut(f)}, nil
	})
}

// SeedLocaleOut is a language that has starter data.
type SeedLocaleOut struct {
	Code string `json:"code" example:"en-US"`
	Name string `json:"name" example:"American English"`
}

func (h *handlers) registerSeeds(a huma.API) {
	tags := []string{"Seeds"}
	type localesOutput struct{ Body []SeedLocaleOut }
	type seedInput struct {
		Body struct {
			Locale string `json:"locale" minLength:"2" maxLength:"16" example:"en-US" doc:"A code from GET /api/v1/seeds/locales"`
		}
	}
	type seedUnitsOutput struct {
		Body struct {
			Units int64 `json:"units" doc:"Units added. Names the group already had are skipped."`
		}
	}
	type seedFoodsOutput struct {
		Body struct {
			Labels int64 `json:"labels" doc:"Labels added"`
			Foods  int64 `json:"foods" doc:"Foods added. Names the group already had are skipped."`
		}
	}

	huma.Register(a, huma.Operation{
		OperationID: "list-seed-locales", Method: http.MethodGet, Path: "/api/v1/seeds/locales",
		Summary: "Languages that have starter data", Tags: tags, Security: signedIn, Errors: []int{http.StatusUnauthorized},
	}, func(ctx context.Context, _ *struct{}) (*localesOutput, error) {
		if _, err := member(ctx); err != nil {
			return nil, err
		}
		out := &localesOutput{Body: []SeedLocaleOut{}}
		for _, l := range seed.Locales() {
			out.Body = append(out.Body, SeedLocaleOut{Code: l.Code, Name: l.Name})
		}
		return out, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "seed-units", Method: http.MethodPost, Path: "/api/v1/seeds/units",
		Summary: "Add the starter units", Description: organizeNote + " You can run it again or in another language: it only adds names the group does not have.",
		Tags: tags, Security: signedIn, Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *seedInput) (*seedUnitsOutput, error) {
		sc, err := organizer(ctx)
		if err != nil {
			return nil, err
		}
		n, err := h.Catalog.SeedUnits(ctx, sc, in.Body.Locale)
		if err != nil {
			return nil, h.fail(ctx, "seed units", err)
		}
		out := &seedUnitsOutput{}
		out.Body.Units = n
		return out, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "seed-foods", Method: http.MethodPost, Path: "/api/v1/seeds/foods",
		Summary: "Add the starter foods and labels", Description: organizeNote + " You can run it again or in another language: it only adds names the group does not have.",
		Tags: tags, Security: signedIn, Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *seedInput) (*seedFoodsOutput, error) {
		sc, err := organizer(ctx)
		if err != nil {
			return nil, err
		}
		res, err := h.Catalog.SeedFoods(ctx, sc, in.Body.Locale)
		if err != nil {
			return nil, h.fail(ctx, "seed foods", err)
		}
		out := &seedFoodsOutput{}
		out.Body.Labels, out.Body.Foods = res.Labels, res.Foods
		return out, nil
	})
}
