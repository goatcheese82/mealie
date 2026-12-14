package catalog

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/store"
)

// mergedAliases returns the aliases of the item that stays: its own, then
// the names and aliases of the item that goes. It leaves out the names
// that the item that stays already has.
func mergedAliases(own []string, ownNames []string, others ...string) []string {
	has := map[string]bool{}
	for _, n := range ownNames {
		has[strings.ToLower(strings.TrimSpace(n))] = true
	}
	out := []string{}
	for _, a := range cleanList(append(append([]string{}, own...), others...)) {
		if !has[strings.ToLower(a)] {
			out = append(out, a)
		}
	}
	return out
}

// MergeFoods makes every use of the food fromID a use of the food intoID,
// and deletes fromID. Recipe lines, on-hand marks and substitutions move
// to intoID. The names of fromID become aliases of intoID, so that the
// ingredient parser still knows them.
func (s *Service) MergeFoods(ctx context.Context, sc Scope, fromID, intoID uuid.UUID) (Food, error) {
	if fromID == intoID {
		return Food{}, ErrSameItem
	}
	err := s.inTx(ctx, func(q *store.Queries) error {
		from, err := q.GetFood(ctx, store.GetFoodParams{ID: fromID, GroupID: sc.GroupID, HouseholdID: sc.HouseholdID})
		if err != nil {
			return err
		}
		into, err := q.GetFood(ctx, store.GetFoodParams{ID: intoID, GroupID: sc.GroupID, HouseholdID: sc.HouseholdID})
		if err != nil {
			return err
		}
		if err := q.MergeFoodIngredients(ctx, store.MergeFoodIngredientsParams{IntoID: &intoID, FromID: &fromID, GroupID: sc.GroupID}); err != nil {
			return err
		}
		if err := q.MergeFoodShoppingItems(ctx, store.MergeFoodShoppingItemsParams{IntoID: &intoID, FromID: &fromID, GroupID: sc.GroupID}); err != nil {
			return err
		}
		if err := q.MergeFoodOnHand(ctx, store.MergeFoodOnHandParams{IntoID: intoID, FromID: fromID, GroupID: sc.GroupID}); err != nil {
			return err
		}
		if err := q.MergeFoodSubstitutionsOut(ctx, store.MergeFoodSubstitutionsOutParams{IntoID: intoID, FromID: fromID, GroupID: sc.GroupID}); err != nil {
			return err
		}
		if err := q.MergeFoodSubstitutionsIn(ctx, store.MergeFoodSubstitutionsInParams{IntoID: &intoID, FromID: &fromID, GroupID: sc.GroupID}); err != nil {
			return err
		}
		if err := q.MergeFoodRecipeSubstitutions(ctx, store.MergeFoodRecipeSubstitutionsParams{IntoID: &intoID, FromID: &fromID, GroupID: sc.GroupID}); err != nil {
			return err
		}
		if err := q.DeleteSelfRecipeSubstitutions(ctx, sc.GroupID); err != nil {
			return err
		}
		aliases := mergedAliases(into.Food.Aliases, []string{into.Food.Name, into.Food.PluralName},
			append([]string{from.Food.Name, from.Food.PluralName}, from.Food.Aliases...)...)
		if err := q.SetFoodAliases(ctx, store.SetFoodAliasesParams{Aliases: aliases, ID: intoID, GroupID: sc.GroupID}); err != nil {
			return err
		}
		// What still points at the merged food goes with it.
		_, err = q.DeleteFood(ctx, store.DeleteFoodParams{ID: fromID, GroupID: sc.GroupID})
		return err
	})
	if err != nil {
		return Food{}, mapErr(err)
	}
	return s.GetFood(ctx, sc, intoID)
}

// MergeUnits makes every use of the unit fromID a use of the unit intoID,
// and deletes fromID. The names of fromID become aliases of intoID.
func (s *Service) MergeUnits(ctx context.Context, sc Scope, fromID, intoID uuid.UUID) (store.Unit, error) {
	if fromID == intoID {
		return store.Unit{}, ErrSameItem
	}
	err := s.inTx(ctx, func(q *store.Queries) error {
		from, err := q.GetUnit(ctx, store.GetUnitParams{ID: fromID, GroupID: sc.GroupID})
		if err != nil {
			return err
		}
		into, err := q.GetUnit(ctx, store.GetUnitParams{ID: intoID, GroupID: sc.GroupID})
		if err != nil {
			return err
		}
		if err := q.MergeUnitIngredients(ctx, store.MergeUnitIngredientsParams{IntoID: &intoID, FromID: &fromID, GroupID: sc.GroupID}); err != nil {
			return err
		}
		if err := q.MergeUnitShoppingItems(ctx, store.MergeUnitShoppingItemsParams{IntoID: &intoID, FromID: &fromID, GroupID: sc.GroupID}); err != nil {
			return err
		}
		aliases := mergedAliases(into.Aliases,
			[]string{into.Name, into.PluralName, into.Abbreviation, into.PluralAbbreviation},
			append([]string{from.Name, from.PluralName, from.Abbreviation, from.PluralAbbreviation}, from.Aliases...)...)
		if err := q.SetUnitAliases(ctx, store.SetUnitAliasesParams{Aliases: aliases, ID: intoID, GroupID: sc.GroupID}); err != nil {
			return err
		}
		_, err = q.DeleteUnit(ctx, store.DeleteUnitParams{ID: fromID, GroupID: sc.GroupID})
		return err
	})
	if err != nil {
		return store.Unit{}, mapErr(err)
	}
	return s.GetUnit(ctx, sc, intoID)
}
