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
	OnHand        bool
	Substitutions []Substitution
}

// Substitution is something that can replace a food: another food, what
// the note describes, or both.
type Substitution struct {
	// FoodID is nil when the substitution is only a note.
	FoodID         *uuid.UUID
	FoodName       string
	FoodPluralName string
	Note           string
}

// SubstitutionInput is a substitution to save. It needs a food or a note.
type SubstitutionInput struct {
	FoodID *uuid.UUID
	Note   string
}

// SubstitutionRows returns the JSON rows for the insert queries. It trims
// the notes, drops empty entries and drops a food that is named twice.
// extra adds fields to each row.
func SubstitutionRows(in []SubstitutionInput, extra map[string]any) []map[string]any {
	rows := []map[string]any{}
	seen := map[uuid.UUID]bool{}
	for _, sub := range in {
		note := strings.TrimSpace(sub.Note)
		if sub.FoodID == nil && note == "" {
			continue
		}
		if sub.FoodID != nil {
			if seen[*sub.FoodID] {
				continue
			}
			seen[*sub.FoodID] = true
		}
		row := map[string]any{"substitute_food_id": sub.FoodID, "note": note, "position": len(rows)}
		for k, v := range extra {
			row[k] = v
		}
		rows = append(rows, row)
	}
	return rows
}

// FoodSubstitutions returns the substitutions of each of the foods.
func FoodSubstitutions(ctx context.Context, q *store.Queries, foodIDs []uuid.UUID) (map[uuid.UUID][]Substitution, error) {
	out := map[uuid.UUID][]Substitution{}
	if len(foodIDs) == 0 {
		return out, nil
	}
	rows, err := q.ListFoodSubstitutions(ctx, foodIDs)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		sub := Substitution{FoodID: r.SubstituteFoodID, Note: r.Note}
		if r.SubstituteName != nil {
			sub.FoodName = *r.SubstituteName
		}
		if r.SubstitutePluralName != nil {
			sub.FoodPluralName = *r.SubstitutePluralName
		}
		out[r.FoodID] = append(out[r.FoodID], sub)
	}
	return out, nil
}

// setSubstitutions replaces the substitutions of a food.
func setSubstitutions(ctx context.Context, q *store.Queries, sc Scope, foodID uuid.UUID, in []SubstitutionInput) error {
	for _, sub := range in {
		if sub.FoodID != nil && *sub.FoodID == foodID {
			return ErrSameItem
		}
	}
	if err := q.DeleteFoodSubstitutions(ctx, store.DeleteFoodSubstitutionsParams{FoodID: foodID, GroupID: sc.GroupID}); err != nil {
		return err
	}
	rows := SubstitutionRows(in, nil)
	if len(rows) == 0 {
		return nil
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	return q.InsertFoodSubstitutions(ctx, store.InsertFoodSubstitutionsParams{FoodID: foodID, GroupID: sc.GroupID, Rows: raw})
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
	// Substitutions replaces the food's substitutions.
	Substitutions []SubstitutionInput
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
	out := page(rows, pq.Limit,
		func(r store.ListFoodsRow) cursor { return cursor{Rank: r.Rank, Name: r.SortName, ID: r.ID} },
		func(r store.ListFoodsRow) Food {
			return Food{
				Food: store.Food{
					ID: r.ID, GroupID: r.GroupID, Name: r.Name, PluralName: r.PluralName, Description: r.Description,
					LabelID: r.LabelID, Aliases: r.Aliases, Extras: r.Extras, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
				},
				OnHand: r.OnHand,
			}
		})
	ids := make([]uuid.UUID, len(out.Items))
	for i, f := range out.Items {
		ids[i] = f.ID
	}
	subs, err := FoodSubstitutions(ctx, s.q, ids)
	if err != nil {
		return Page[Food]{}, err
	}
	for i := range out.Items {
		out.Items[i].Substitutions = subs[out.Items[i].ID]
	}
	return out, nil
}

// GetFood returns one food of the group.
func (s *Service) GetFood(ctx context.Context, sc Scope, id uuid.UUID) (Food, error) {
	row, err := s.q.GetFood(ctx, store.GetFoodParams{ID: id, GroupID: sc.GroupID, HouseholdID: sc.HouseholdID})
	if err != nil {
		return Food{}, mapErr(err)
	}
	subs, err := FoodSubstitutions(ctx, s.q, []uuid.UUID{id})
	if err != nil {
		return Food{}, err
	}
	return Food{Food: row.Food, OnHand: row.OnHand, Substitutions: subs[id]}, nil
}

// CreateFood adds a food to the group.
func (s *Service) CreateFood(ctx context.Context, sc Scope, in FoodInput) (Food, error) {
	name, plural, aliases, extras, err := in.params()
	if err != nil {
		return Food{}, err
	}
	var id uuid.UUID
	err = s.inTx(ctx, func(q *store.Queries) error {
		f, err := q.CreateFood(ctx, store.CreateFoodParams{
			GroupID: sc.GroupID, Name: name, PluralName: plural, Description: in.Description,
			LabelID: in.LabelID, Aliases: aliases, Extras: extras,
		})
		if err != nil {
			return err
		}
		id = f.ID
		return setSubstitutions(ctx, q, sc, id, in.Substitutions)
	})
	if err != nil {
		return Food{}, mapErr(err)
	}
	return s.GetFood(ctx, sc, id)
}

// UpdateFood replaces a food's fields and its substitutions.
func (s *Service) UpdateFood(ctx context.Context, sc Scope, id uuid.UUID, in FoodInput) (Food, error) {
	name, plural, aliases, extras, err := in.params()
	if err != nil {
		return Food{}, err
	}
	err = s.inTx(ctx, func(q *store.Queries) error {
		if _, err := q.UpdateFood(ctx, store.UpdateFoodParams{
			ID: id, GroupID: sc.GroupID, Name: name, PluralName: plural, Description: in.Description,
			LabelID: in.LabelID, Aliases: aliases, Extras: extras,
		}); err != nil {
			return err
		}
		return setSubstitutions(ctx, q, sc, id, in.Substitutions)
	})
	if err != nil {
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
