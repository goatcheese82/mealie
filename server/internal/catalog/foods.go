package catalog

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/seed"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// Food is a food and whether the caller's household has it.
type Food struct {
	store.Food
	OnHand bool
}

// FoodInput is what a caller can set on a food.
type FoodInput struct {
	Name        string
	PluralName  string
	Description string
	LabelID     *uuid.UUID
	Aliases     []string
	// Extras is free-form data for integrations. Nil stores an empty object.
	Extras map[string]any
}

func (in *FoodInput) params() (name, plural string, aliases []string, extras []byte, err error) {
	if in.Extras == nil {
		in.Extras = map[string]any{}
	}
	extras, err = json.Marshal(in.Extras)
	return strings.TrimSpace(in.Name), strings.TrimSpace(in.PluralName), cleanList(in.Aliases), extras, err
}

// FoodFilter narrows a food list.
type FoodFilter struct {
	// LabelID keeps only foods with this label.
	LabelID *uuid.UUID
}

// ListFoods returns a page of the group's foods with the household's on-hand flag.
func (s *Service) ListFoods(ctx context.Context, sc Scope, pq PageQuery, f FoodFilter) (Page[Food], error) {
	k, err := pq.keyset()
	if err != nil {
		return Page[Food]{}, err
	}
	rows, err := s.q.ListFoods(ctx, store.ListFoodsParams{
		GroupID: sc.GroupID, HouseholdID: sc.HouseholdID, LabelID: f.LabelID, Q: k.q, Pattern: k.pattern,
		AfterRank: k.after.Rank, AfterName: k.after.Name, AfterID: k.after.ID, Lim: k.limit,
	})
	if err != nil {
		return Page[Food]{}, err
	}
	return page(rows, pq.Limit,
		func(r store.ListFoodsRow) cursor { return cursor{Rank: r.Rank, Name: r.SortName, ID: r.ID} },
		func(r store.ListFoodsRow) Food {
			return Food{
				Food: store.Food{
					ID: r.ID, GroupID: r.GroupID, Name: r.Name, PluralName: r.PluralName, Description: r.Description,
					LabelID: r.LabelID, Aliases: r.Aliases, Extras: r.Extras, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
				},
				OnHand: r.OnHand,
			}
		}), nil
}

// GetFood returns one food of the group.
func (s *Service) GetFood(ctx context.Context, sc Scope, id uuid.UUID) (Food, error) {
	row, err := s.q.GetFood(ctx, store.GetFoodParams{ID: id, GroupID: sc.GroupID, HouseholdID: sc.HouseholdID})
	if err != nil {
		return Food{}, mapErr(err)
	}
	return Food{Food: row.Food, OnHand: row.OnHand}, nil
}

// CreateFood adds a food to the group.
func (s *Service) CreateFood(ctx context.Context, sc Scope, in FoodInput) (Food, error) {
	name, plural, aliases, extras, err := in.params()
	if err != nil {
		return Food{}, err
	}
	f, err := s.q.CreateFood(ctx, store.CreateFoodParams{
		GroupID: sc.GroupID, Name: name, PluralName: plural, Description: in.Description,
		LabelID: in.LabelID, Aliases: aliases, Extras: extras,
	})
	return Food{Food: f}, mapErr(err)
}

// UpdateFood replaces a food's fields.
func (s *Service) UpdateFood(ctx context.Context, sc Scope, id uuid.UUID, in FoodInput) (Food, error) {
	name, plural, aliases, extras, err := in.params()
	if err != nil {
		return Food{}, err
	}
	if _, err := s.q.UpdateFood(ctx, store.UpdateFoodParams{
		ID: id, GroupID: sc.GroupID, Name: name, PluralName: plural, Description: in.Description,
		LabelID: in.LabelID, Aliases: aliases, Extras: extras,
	}); err != nil {
		return Food{}, mapErr(err)
	}
	return s.GetFood(ctx, sc, id)
}

// DeleteFood removes a food from the group.
func (s *Service) DeleteFood(ctx context.Context, sc Scope, id uuid.UUID) error {
	return deleted(s.q.DeleteFood(ctx, store.DeleteFoodParams{ID: id, GroupID: sc.GroupID}))
}

// SetFoodOnHand records whether the caller's household has the food.
func (s *Service) SetFoodOnHand(ctx context.Context, sc Scope, id uuid.UUID, onHand bool) (Food, error) {
	if _, err := s.GetFood(ctx, sc, id); err != nil {
		return Food{}, err
	}
	var err error
	if onHand {
		err = s.q.SetFoodOnHand(ctx, store.SetFoodOnHandParams{HouseholdID: sc.HouseholdID, FoodID: id, GroupID: sc.GroupID})
	} else {
		err = s.q.UnsetFoodOnHand(ctx, store.UnsetFoodOnHandParams{HouseholdID: sc.HouseholdID, FoodID: id})
	}
	if err != nil {
		return Food{}, mapErr(err)
	}
	return s.GetFood(ctx, sc, id)
}

// SeedResult counts what a seed run added.
type SeedResult struct {
	Labels int64
	Foods  int64
}

// SeedFoods adds the starter labels and foods of a locale. It skips names
// the group already has.
func (s *Service) SeedFoods(ctx context.Context, sc Scope, locale string) (SeedResult, error) {
	if !seed.HasLocale(locale) {
		return SeedResult{}, ErrBadLocale
	}
	labels, foods, err := seed.Foods(locale)
	if err != nil {
		return SeedResult{}, err
	}
	rows, err := json.Marshal(foods)
	if err != nil {
		return SeedResult{}, err
	}
	var res SeedResult
	err = s.inTx(ctx, func(q *store.Queries) error {
		// Labels come first so that each food can link to its label.
		if res.Labels, err = q.SeedLabels(ctx, store.SeedLabelsParams{GroupID: sc.GroupID, Names: labels}); err != nil {
			return err
		}
		res.Foods, err = q.SeedFoods(ctx, store.SeedFoodsParams{GroupID: sc.GroupID, Rows: rows})
		return err
	})
	return res, err
}
