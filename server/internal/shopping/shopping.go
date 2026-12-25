// Package shopping keeps the shopping lists of a household: their items,
// the merge of items that are the same thing, and the recipes that put
// items on a list.
package shopping

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// Errors that the API maps to HTTP statuses.
var (
	ErrNotFound = errors.New("shopping: not found")
	// ErrNoName means that a list has no name.
	ErrNoName = errors.New("shopping: a list needs a name")
	// ErrNoContent means that an item has no food and no note.
	ErrNoContent = errors.New("shopping: an item needs a food or a note")
	// ErrBadUnit, ErrBadFood and ErrBadLabel mean that the group does not have the thing.
	ErrBadUnit  = errors.New("shopping: the unit does not exist")
	ErrBadFood  = errors.New("shopping: the food does not exist")
	ErrBadLabel = errors.New("shopping: the label does not exist")
	// ErrBadRecipe means that a recipe is not in the group.
	ErrBadRecipe = errors.New("shopping: the recipe does not exist")
	// ErrBadOrder means that a new order names an item or a label two times.
	ErrBadOrder = errors.New("shopping: an id is in the order two times")
	// ErrTooManyLists and ErrTooManyItems mean that a limit is reached.
	ErrTooManyLists = errors.New("shopping: too many lists")
	ErrTooManyItems = errors.New("shopping: too many items")
)

// Limits.
const (
	// MaxLists is the most lists of one household.
	MaxLists = 100
	// MaxItems is the most items of one list.
	MaxItems = 1000
	MaxName  = 256
	MaxNote  = 1000
	// MaxQuantity is the largest quantity of an item, and MaxScale the
	// most batches of a recipe in one request.
	MaxQuantity = 1e6
	MaxScale    = 1000
	// maxDepth is how deep recipes in recipes go when a recipe puts its
	// lines on a list.
	maxDepth = 5
)

// Unit is the part of a unit that a line of a list needs.
type Unit struct {
	ID                 uuid.UUID
	Name               string
	PluralName         string
	Abbreviation       string
	PluralAbbreviation string
	UseAbbreviation    bool
	Fraction           bool
}

// Food is the part of a food that a line of a list needs.
type Food struct {
	ID         uuid.UUID
	Name       string
	PluralName string
}

// Item is one line of a list.
type Item struct {
	ID       uuid.UUID
	Position int32
	Checked  bool
	// Quantity is 0 for an item without an amount.
	Quantity float64
	Unit     *Unit
	Food     *Food
	// LabelID is the label that the item shows below: its own label, or
	// the label of its food.
	LabelID *uuid.UUID
	// OwnLabelID is the label that a person gave to the item.
	OwnLabelID *uuid.UUID
	Note       string
	// Parts are the parts of the item that come from recipes.
	Parts     []Part
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ListRecipe is a recipe that put items on a list.
type ListRecipe struct {
	Recipe recipes.Summary
	// Scale is how many batches of the recipe the list has. It is 0 when
	// only checked items have the recipe.
	Scale float64
}

// Label is a label of the group.
type Label struct {
	ID    uuid.UUID
	Name  string
	Color string
}

// Summary is a list without its items.
type Summary struct {
	store.ShoppingList
	ItemCount int32
	// OpenCount is how many items are not checked.
	OpenCount int32
}

// List is a list with its items.
type List struct {
	store.ShoppingList
	// Items are in the order of their positions.
	Items []Item
	// Recipes are the recipes that the items come from, by name.
	Recipes []ListRecipe
	// Labels are all labels of the group, in the order of this list.
	Labels []Label
}

// ItemInput is what a person writes for an item.
type ItemInput struct {
	Quantity float64
	UnitID   *uuid.UUID
	FoodID   *uuid.UUID
	// LabelID is nil for the label of the food.
	LabelID *uuid.UUID
	Note    string
}

func (in *ItemInput) clean() error {
	in.Note = strings.TrimSpace(in.Note)
	if in.FoodID == nil && in.Note == "" {
		return ErrNoContent
	}
	in.Quantity = round(in.Quantity)
	return nil
}

// RecipeInput is a recipe that a person puts on a list.
type RecipeInput struct {
	RecipeID uuid.UUID
	// Scale is how many batches. It is 1 when it is 0.
	Scale float64
	// IngredientIDs are the lines of the recipe to use. Nil uses all lines
	// except the ones for a food that the household has on hand.
	IngredientIDs []uuid.UUID
}

// Service reads and writes shopping lists.
type Service struct {
	pool    *pgxpool.Pool
	q       *store.Queries
	recipes *recipes.Service
	changed atomic.Pointer[func(listID uuid.UUID)]
}

// OnChange sets the function that hears of each change of the items of a
// list, after the change is saved. It runs in the request and must not
// take long.
func (s *Service) OnChange(fn func(listID uuid.UUID)) { s.changed.Store(&fn) }

// New returns a Service.
func New(pool *pgxpool.Pool, recipeSvc *recipes.Service) *Service {
	return &Service{pool: pool, q: store.New(pool), recipes: recipeSvc}
}

func mapErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "23503" && pgErr.ConstraintName == "shopping_list_items_unit_fkey":
			return ErrBadUnit
		case pgErr.Code == "23503" && pgErr.ConstraintName == "shopping_list_items_food_fkey":
			return ErrBadFood
		case pgErr.Code == "23503" && pgErr.ConstraintName == "shopping_list_items_label_fkey":
			return ErrBadLabel
		case pgErr.Code == "23503" && pgErr.ConstraintName == "shopping_list_item_recipes_recipe_fkey":
			return ErrBadRecipe
		case pgErr.Code == "23514" && pgErr.ConstraintName == "shopping_list_items_content_check":
			return ErrNoContent
		}
	}
	return err
}

// Lists returns the lists of the household, the newest first.
func (s *Service) Lists(ctx context.Context, a recipes.Actor) ([]Summary, error) {
	rows, err := s.q.ListShoppingLists(ctx, a.HouseholdID)
	if err != nil {
		return nil, err
	}
	out := make([]Summary, len(rows))
	for i, r := range rows {
		out[i] = Summary{ShoppingList: r.ShoppingList, ItemCount: r.ItemCount, OpenCount: r.OpenCount}
	}
	return out, nil
}

// Create makes an empty list.
func (s *Service) Create(ctx context.Context, a recipes.Actor, name string) (List, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return List{}, ErrNoName
	}
	var out List
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		// One new list at a time for a household, so the limit holds.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('shopping_lists:' || $1::uuid::text, 0))", a.HouseholdID); err != nil {
			return err
		}
		n, err := q.CountShoppingLists(ctx, a.HouseholdID)
		if err != nil {
			return err
		}
		if n >= MaxLists {
			return ErrTooManyLists
		}
		row, err := q.CreateShoppingList(ctx, store.CreateShoppingListParams{
			GroupID: a.GroupID, HouseholdID: a.HouseholdID, UserID: &a.UserID, Name: name,
		})
		if err != nil {
			return err
		}
		out, err = s.read(ctx, q, a, row)
		return err
	})
	return out, mapErr(err)
}

// Get returns one list of the household with its items.
func (s *Service) Get(ctx context.Context, a recipes.Actor, id uuid.UUID) (List, error) {
	var out List
	// One transaction, so the items and their parts are from the same moment.
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		row, err := q.GetShoppingList(ctx, store.GetShoppingListParams{ID: id, HouseholdID: a.HouseholdID})
		if err != nil {
			return err
		}
		out, err = s.read(ctx, q, a, row)
		return err
	})
	return out, mapErr(err)
}

// Rename gives a list a new name.
func (s *Service) Rename(ctx context.Context, a recipes.Actor, id uuid.UUID, name string) (List, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return List{}, ErrNoName
	}
	var out List
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		row, err := q.RenameShoppingList(ctx, store.RenameShoppingListParams{Name: name, ID: id, HouseholdID: a.HouseholdID})
		if err != nil {
			return err
		}
		out, err = s.read(ctx, q, a, row)
		return err
	})
	return out, mapErr(err)
}

// Delete removes a list and its items.
func (s *Service) Delete(ctx context.Context, a recipes.Actor, id uuid.UUID) error {
	n, err := s.q.DeleteShoppingList(ctx, store.DeleteShoppingListParams{ID: id, HouseholdID: a.HouseholdID})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// read gives a list as the API shows it.
func (s *Service) read(ctx context.Context, q *store.Queries, a recipes.Actor, row store.ShoppingList) (List, error) {
	out := List{ShoppingList: row, Items: []Item{}, Recipes: []ListRecipe{}, Labels: []Label{}}
	items, err := q.ListShoppingListItems(ctx, row.ID)
	if err != nil {
		return List{}, err
	}
	parts, err := q.ListShoppingListItemRecipes(ctx, row.ID)
	if err != nil {
		return List{}, err
	}
	labels, err := q.ListShoppingListLabels(ctx, store.ListShoppingListLabelsParams{ListID: row.ID, GroupID: row.GroupID})
	if err != nil {
		return List{}, err
	}
	for _, l := range labels {
		out.Labels = append(out.Labels, Label{ID: l.ID, Name: l.Name, Color: l.Color})
	}

	byItem := map[uuid.UUID][]Part{}
	for _, p := range parts {
		byItem[p.ItemID] = append(byItem[p.ItemID], Part{RecipeID: p.RecipeID, Quantity: p.Quantity, Scale: p.Scale, Note: p.Note})
	}
	scales := map[uuid.UUID]float64{}
	var recipeIDs []uuid.UUID
	for _, r := range items {
		item := Item{
			ID: r.ID, Position: r.Position, Checked: r.Checked, Quantity: r.Quantity, Note: r.Note,
			OwnLabelID: r.LabelID, LabelID: r.LabelID, Parts: byItem[r.ID],
			CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		}
		if item.Parts == nil {
			item.Parts = []Part{}
		}
		if r.UnitID != nil && r.UnitName != nil {
			item.Unit = &Unit{
				ID: *r.UnitID, Name: *r.UnitName, PluralName: val(r.UnitPluralName),
				Abbreviation: val(r.UnitAbbreviation), PluralAbbreviation: val(r.UnitPluralAbbreviation),
				UseAbbreviation: val(r.UnitUseAbbreviation), Fraction: val(r.UnitFraction),
			}
		}
		if r.FoodID != nil && r.FoodName != nil {
			item.Food = &Food{ID: *r.FoodID, Name: *r.FoodName, PluralName: val(r.FoodPluralName)}
			if item.LabelID == nil {
				item.LabelID = r.FoodLabelID
			}
		}
		for _, p := range item.Parts {
			if _, ok := scales[p.RecipeID]; !ok {
				recipeIDs = append(recipeIDs, p.RecipeID)
			}
			scale := p.Scale
			if r.Checked {
				scale = 0
			}
			scales[p.RecipeID] = max(scales[p.RecipeID], scale)
		}
		out.Items = append(out.Items, item)
	}

	found, err := s.recipes.Summaries(ctx, a, recipeIDs)
	if err != nil {
		return List{}, err
	}
	for _, id := range recipeIDs {
		if summary, ok := found[id]; ok {
			out.Recipes = append(out.Recipes, ListRecipe{Recipe: summary, Scale: scales[id]})
		}
	}
	slices.SortStableFunc(out.Recipes, func(x, y ListRecipe) int {
		return strings.Compare(strings.ToLower(x.Recipe.Name), strings.ToLower(y.Recipe.Name))
	})
	return out, nil
}

func val[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}

// change runs fn on the items of a list, writes what fn changed, and
// returns the list as it is then. Only one change works on a list at a time.
func (s *Service) change(ctx context.Context, a recipes.Actor, listID uuid.UUID, fn func(q *store.Queries, sh *sheet) error) (List, error) {
	var out List
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		row, err := q.LockShoppingList(ctx, store.LockShoppingListParams{ID: listID, HouseholdID: a.HouseholdID})
		if err != nil {
			return err
		}
		sh, err := load(ctx, q, row)
		if err != nil {
			return err
		}
		if err := fn(q, sh); err != nil {
			return err
		}
		if err := save(ctx, q, row, sh); err != nil {
			return err
		}
		row, err = q.TouchShoppingList(ctx, row.ID)
		if err != nil {
			return err
		}
		out, err = s.read(ctx, q, a, row)
		return err
	})
	if err == nil {
		if fn := s.changed.Load(); fn != nil {
			(*fn)(listID)
		}
	}
	return out, mapErr(err)
}

func load(ctx context.Context, q *store.Queries, row store.ShoppingList) (*sheet, error) {
	sh := &sheet{measures: map[uuid.UUID]Measure{}, newID: func() uuid.UUID { return uuid.Must(uuid.NewV7()) }}
	items, err := q.ListShoppingListItems(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	byID := map[uuid.UUID]*line{}
	for _, r := range items {
		l := &line{
			ID: r.ID, Position: r.Position, Checked: r.Checked, Quantity: r.Quantity,
			UnitID: r.UnitID, FoodID: r.FoodID, LabelID: r.LabelID, Note: r.Note,
		}
		byID[l.ID] = l
		sh.lines = append(sh.lines, l)
	}
	parts, err := q.ListShoppingListItemRecipes(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	for _, p := range parts {
		if l := byID[p.ItemID]; l != nil {
			l.Parts = append(l.Parts, Part{RecipeID: p.RecipeID, Quantity: p.Quantity, Scale: p.Scale, Note: p.Note})
		}
	}
	measures, err := q.ListUnitMeasures(ctx, row.GroupID)
	if err != nil {
		return nil, err
	}
	for _, m := range measures {
		sh.measures[m.ID] = Measure{Quantity: val(m.StandardQuantity), Unit: val(m.StandardUnit)}
	}
	return sh, nil
}

func save(ctx context.Context, q *store.Queries, row store.ShoppingList, sh *sheet) error {
	type itemRow struct {
		ID       uuid.UUID  `json:"id"`
		Position int32      `json:"position"`
		Checked  bool       `json:"checked"`
		Quantity float64    `json:"quantity"`
		UnitID   *uuid.UUID `json:"unit_id"`
		FoodID   *uuid.UUID `json:"food_id"`
		LabelID  *uuid.UUID `json:"label_id"`
		Note     string     `json:"note"`
	}
	type partRow struct {
		ItemID   uuid.UUID `json:"item_id"`
		RecipeID uuid.UUID `json:"recipe_id"`
		Quantity float64   `json:"quantity"`
		Scale    float64   `json:"scale"`
		Note     string    `json:"note"`
	}
	var (
		gone, reparted []uuid.UUID
		rows           []itemRow
		parts          []partRow
		left           int
	)
	for _, l := range sh.lines {
		switch {
		case l.gone && !l.fresh:
			gone = append(gone, l.ID)
			continue
		case l.gone:
			continue
		}
		left++
		if l.dirty {
			rows = append(rows, itemRow{
				ID: l.ID, Position: l.Position, Checked: l.Checked, Quantity: l.Quantity,
				UnitID: l.UnitID, FoodID: l.FoodID, LabelID: l.LabelID, Note: l.Note,
			})
		}
		if l.parts {
			if !l.fresh {
				reparted = append(reparted, l.ID)
			}
			for _, p := range l.Parts {
				parts = append(parts, partRow{ItemID: l.ID, RecipeID: p.RecipeID, Quantity: p.Quantity, Scale: p.Scale, Note: p.Note})
			}
		}
	}
	if left > MaxItems {
		return ErrTooManyItems
	}
	if len(gone) > 0 {
		if err := q.DeleteShoppingListItems(ctx, store.DeleteShoppingListItemsParams{ListID: row.ID, Ids: gone}); err != nil {
			return err
		}
	}
	if len(rows) > 0 {
		data, err := json.Marshal(rows)
		if err != nil {
			return err
		}
		if err := q.UpsertShoppingListItems(ctx, store.UpsertShoppingListItemsParams{ListID: row.ID, GroupID: row.GroupID, Rows: data}); err != nil {
			return err
		}
	}
	if len(reparted) > 0 {
		if err := q.DeleteShoppingListItemRecipes(ctx, store.DeleteShoppingListItemRecipesParams{ListID: row.ID, ItemIds: reparted}); err != nil {
			return err
		}
	}
	if len(parts) > 0 {
		data, err := json.Marshal(parts)
		if err != nil {
			return err
		}
		if err := q.InsertShoppingListItemRecipes(ctx, store.InsertShoppingListItemRecipesParams{GroupID: row.GroupID, Rows: data}); err != nil {
			return err
		}
	}
	return nil
}

func (sh *sheet) find(id uuid.UUID) *line {
	for _, l := range sh.lines {
		if l.ID == id && !l.gone {
			return l
		}
	}
	return nil
}

// AddItems puts items on a list. An item goes into an item that is the
// same thing, when the list has one that is not checked.
func (s *Service) AddItems(ctx context.Context, a recipes.Actor, listID uuid.UUID, items []ItemInput) (List, error) {
	for i := range items {
		if err := items[i].clean(); err != nil {
			return List{}, err
		}
	}
	return s.change(ctx, a, listID, func(_ *store.Queries, sh *sheet) error {
		for _, in := range items {
			sh.add(line{Quantity: in.Quantity, UnitID: in.UnitID, FoodID: in.FoodID, LabelID: in.LabelID, Note: in.Note}, guess)
		}
		return nil
	})
}

// UpdateItem changes an item. When the item is then the same thing as
// another item that is not checked, the two become one item.
func (s *Service) UpdateItem(ctx context.Context, a recipes.Actor, listID, itemID uuid.UUID, in ItemInput, checked bool) (List, error) {
	if err := in.clean(); err != nil {
		return List{}, err
	}
	return s.change(ctx, a, listID, func(_ *store.Queries, sh *sheet) error {
		l := sh.find(itemID)
		if l == nil {
			return ErrNotFound
		}
		sh.setUnit(l, in.UnitID)
		l.Quantity, l.FoodID, l.LabelID, l.Note, l.Checked = in.Quantity, in.FoodID, in.LabelID, in.Note, checked
		l.dirty = true
		sh.settle(l)
		return nil
	})
}

// DeleteItem removes an item.
func (s *Service) DeleteItem(ctx context.Context, a recipes.Actor, listID, itemID uuid.UUID) (List, error) {
	return s.change(ctx, a, listID, func(_ *store.Queries, sh *sheet) error {
		l := sh.find(itemID)
		if l == nil {
			return ErrNotFound
		}
		l.gone = true
		return nil
	})
}

// SetChecked checks or unchecks items. Nil ids are all items of the list.
// An id that the list does not have is ignored: another person removed
// the item. An item that is no longer checked merges with an item that is
// the same thing.
func (s *Service) SetChecked(ctx context.Context, a recipes.Actor, listID uuid.UUID, ids []uuid.UUID, checked bool) (List, error) {
	return s.change(ctx, a, listID, func(_ *store.Queries, sh *sheet) error {
		for _, l := range slices.Clone(sh.lines) {
			if l.gone || l.Checked == checked || (ids != nil && !slices.Contains(ids, l.ID)) {
				continue
			}
			l.Checked, l.dirty = checked, true
			if !checked {
				sh.settle(l)
			}
		}
		return nil
	})
}

// DeleteChecked removes the checked items of a list.
func (s *Service) DeleteChecked(ctx context.Context, a recipes.Actor, listID uuid.UUID) (List, error) {
	return s.change(ctx, a, listID, func(_ *store.Queries, sh *sheet) error {
		for _, l := range sh.lines {
			if l.Checked {
				l.gone = true
			}
		}
		return nil
	})
}

func hasDuplicate(ids []uuid.UUID) bool {
	seen := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		if seen[id] {
			return true
		}
		seen[id] = true
	}
	return false
}

// Order puts items in a new order. The items of ids get the places that
// they have now, in the order of ids, so the other items stay where they are.
func (s *Service) Order(ctx context.Context, a recipes.Actor, listID uuid.UUID, ids []uuid.UUID) (List, error) {
	if hasDuplicate(ids) {
		return List{}, ErrBadOrder
	}
	return s.change(ctx, a, listID, func(_ *store.Queries, sh *sheet) error {
		sh.reorder(ids)
		return nil
	})
}

// SetLabelOrder sets the order of the labels on a list. The labels that
// ids does not have come after them, by name.
func (s *Service) SetLabelOrder(ctx context.Context, a recipes.Actor, listID uuid.UUID, ids []uuid.UUID) (List, error) {
	if hasDuplicate(ids) {
		return List{}, ErrBadOrder
	}
	return s.change(ctx, a, listID, func(q *store.Queries, _ *sheet) error {
		if err := q.DeleteShoppingListLabels(ctx, listID); err != nil {
			return err
		}
		n, err := q.InsertShoppingListLabels(ctx, store.InsertShoppingListLabelsParams{ListID: listID, LabelIds: ids, GroupID: a.GroupID})
		if err != nil {
			return err
		}
		if int(n) != len(ids) {
			return ErrBadLabel
		}
		return nil
	})
}

// RemoveRecipe takes batches of a recipe off a list. With batches of 0 it
// takes all of them.
func (s *Service) RemoveRecipe(ctx context.Context, a recipes.Actor, listID, recipeID uuid.UUID, batches float64) (List, error) {
	return s.change(ctx, a, listID, func(_ *store.Queries, sh *sheet) error {
		if scale, ok := sh.recipes()[recipeID]; !ok || scale <= 0 {
			return ErrNotFound
		}
		sh.removeRecipe(recipeID, batches)
		return nil
	})
}
