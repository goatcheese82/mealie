package shopping

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// AddRecipes puts the lines of recipes on a list. A line that is another
// recipe gives the lines of that recipe. A line for a food that the
// household has on hand is left out, unless the person named the line.
func (s *Service) AddRecipes(ctx context.Context, a recipes.Actor, listID uuid.UUID, in []RecipeInput) (List, error) {
	ids := make([]uuid.UUID, 0, len(in))
	for i := range in {
		if in[i].Scale == 0 {
			in[i].Scale = 1
		}
		if !slices.Contains(ids, in[i].RecipeID) {
			ids = append(ids, in[i].RecipeID)
		}
	}
	return s.change(ctx, a, listID, func(q *store.Queries, sh *sheet) error {
		// The person must be able to read each recipe.
		found, err := s.recipes.Summaries(ctx, a, ids)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if _, ok := found[id]; !ok {
				return ErrBadRecipe
			}
		}
		book, err := loadBook(ctx, q, a, ids)
		if err != nil {
			return err
		}
		for _, r := range in {
			for _, l := range book.lines(sh, r) {
				sh.add(l, moreBatches)
			}
		}
		return nil
	})
}

// book has the lines of recipes, and of the recipes in them.
type book struct {
	byRecipe map[uuid.UUID][]rowT
	// onHand has the foods that the household has.
	onHand map[uuid.UUID]bool
}

func loadBook(ctx context.Context, q *store.Queries, a recipes.Actor, ids []uuid.UUID) (*book, error) {
	b := &book{byRecipe: map[uuid.UUID][]rowT{}, onHand: map[uuid.UUID]bool{}}
	want := ids
	for depth := 0; depth <= maxDepth && len(want) > 0; depth++ {
		rows, err := q.ListIngredientsForShopping(ctx, store.ListIngredientsForShoppingParams{GroupID: a.GroupID, RecipeIds: want})
		if err != nil {
			return nil, err
		}
		for _, id := range want {
			b.byRecipe[id] = []rowT{}
		}
		var next []uuid.UUID
		for _, r := range rows {
			b.byRecipe[r.RecipeID] = append(b.byRecipe[r.RecipeID], r)
			if ref := r.ReferencedRecipeID; ref != nil {
				if _, have := b.byRecipe[*ref]; !have && !slices.Contains(next, *ref) {
					next = append(next, *ref)
				}
			}
		}
		want = next
	}
	foods, err := q.ListHouseholdFoodIDs(ctx, store.ListHouseholdFoodIDsParams{HouseholdID: a.HouseholdID, GroupID: a.GroupID})
	if err != nil {
		return nil, err
	}
	for _, id := range foods {
		b.onHand[id] = true
	}
	return b, nil
}

// lines gives the items that one recipe puts on a list. Lines of the
// recipe that are the same thing are one item.
func (b *book) lines(sh *sheet, in RecipeInput) []line {
	// The lines of one batch, merged, on a sheet of their own.
	batch := &sheet{measures: sh.measures, newID: uuid.New}
	var walk func(recipeID uuid.UUID, factor float64, named bool, depth int)
	walk = func(recipeID uuid.UUID, factor float64, named bool, depth int) {
		if depth > maxDepth {
			return
		}
		for _, r := range b.byRecipe[recipeID] {
			chosen := in.IngredientIDs != nil && slices.Contains(in.IngredientIDs, r.ID)
			if ref := r.ReferencedRecipeID; ref != nil {
				times := 1.0
				if r.Quantity != nil && *r.Quantity > 0 {
					times = *r.Quantity
				}
				walk(*ref, factor*times, named || chosen, depth+1)
				continue
			}
			switch {
			case chosen:
			case in.IngredientIDs != nil && !named:
				continue
			case r.FoodID != nil && b.onHand[*r.FoodID]:
				continue
			}
			note := strings.TrimSpace(r.Note)
			if r.FoodID == nil && note == "" {
				note = strings.TrimSpace(r.OriginalText)
			}
			if r.FoodID == nil && note == "" {
				continue
			}
			if len(note) > MaxNote {
				note = note[:MaxNote]
				note = strings.ToValidUTF8(note, "")
			}
			quantity := 0.0
			if r.Quantity != nil {
				quantity = round(*r.Quantity * factor)
			}
			batch.add(line{
				Quantity: quantity, UnitID: r.UnitID, FoodID: r.FoodID, Note: note,
				Parts: []Part{{RecipeID: in.RecipeID, Quantity: quantity, Scale: 1, Note: note}},
			}, sameBatch)
		}
	}
	walk(in.RecipeID, 1, false, 0)

	out := make([]line, 0, len(batch.lines))
	for _, l := range batch.lines {
		item := line{Quantity: round(l.Quantity * in.Scale), UnitID: l.UnitID, FoodID: l.FoodID, Note: l.Note}
		for _, p := range l.Parts {
			p.Scale = in.Scale
			item.Parts = append(item.Parts, p)
		}
		out = append(out, item)
	}
	return out
}

// rowT is a line of a recipe as the book has it.
type rowT = store.ListIngredientsForShoppingRow

// RecipeLine is a line of a recipe that can go on a list.
type RecipeLine struct {
	ID uuid.UUID
	// Quantity is 0 for a line without an amount.
	Quantity float64
	Unit     *Unit
	Food     *Food
	// Note is the original text for a line that has no food and no note.
	Note string
	// Recipe is another recipe used as this line. The line brings the
	// lines of that recipe to the list.
	Recipe *recipes.Ref
	// OnHand is true when the household has the food of the line.
	OnHand bool
}

// RecipeLines is a recipe with the lines that can go on a list.
type RecipeLines struct {
	Recipe recipes.Summary
	Lines  []RecipeLine
}

// Lines returns the lines that the recipes can put on a list, in the order
// of ids. A recipe that the person cannot read is not in the answer, and
// each recipe is there one time.
func (s *Service) Lines(ctx context.Context, a recipes.Actor, ids []uuid.UUID) ([]RecipeLines, error) {
	found, err := s.recipes.Summaries(ctx, a, ids)
	if err != nil {
		return nil, err
	}
	rows, err := s.q.ListRecipeLinesForShopping(ctx, store.ListRecipeLinesForShoppingParams{
		HouseholdID: a.HouseholdID, GroupID: a.GroupID, RecipeIds: ids,
	})
	if err != nil {
		return nil, err
	}
	byRecipe := map[uuid.UUID][]RecipeLine{}
	for _, r := range rows {
		l := RecipeLine{ID: r.ID, Note: strings.TrimSpace(r.Note), OnHand: r.OnHand}
		if r.Quantity != nil && *r.Quantity > 0 {
			l.Quantity = *r.Quantity
		}
		if r.UnitID != nil && r.UnitName != nil {
			l.Unit = &Unit{
				ID: *r.UnitID, Name: *r.UnitName, PluralName: val(r.UnitPluralName),
				Abbreviation: val(r.UnitAbbreviation), PluralAbbreviation: val(r.UnitPluralAbbreviation),
				UseAbbreviation: val(r.UnitUseAbbreviation), Fraction: val(r.UnitFraction),
			}
		}
		switch {
		case r.ReferencedRecipeID != nil && r.ReferencedRecipeName != nil:
			l.Recipe = &recipes.Ref{ID: *r.ReferencedRecipeID, Name: *r.ReferencedRecipeName, Slug: val(r.ReferencedRecipeSlug)}
		case r.FoodID != nil && r.FoodName != nil:
			l.Food = &Food{ID: *r.FoodID, Name: *r.FoodName, PluralName: val(r.FoodPluralName)}
		case l.Note == "":
			// The same rule as for the item that the line becomes.
			l.Note = strings.TrimSpace(r.OriginalText)
			if l.Note == "" {
				continue
			}
		}
		byRecipe[r.RecipeID] = append(byRecipe[r.RecipeID], l)
	}
	out := make([]RecipeLines, 0, len(ids))
	seen := map[uuid.UUID]bool{}
	for _, id := range ids {
		summary, ok := found[id]
		if !ok || seen[id] {
			continue
		}
		seen[id] = true
		lines := byRecipe[id]
		if lines == nil {
			lines = []RecipeLine{}
		}
		out = append(out, RecipeLines{Recipe: summary, Lines: lines})
	}
	return out, nil
}
