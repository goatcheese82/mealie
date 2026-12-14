package mealieimport

import (
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/store"
)

// This file plans what the people of a household do with recipes: their
// ratings, comments and timeline, the cookbooks, the meal plan and the
// shopping lists.

var entryTypes = map[string]bool{
	"breakfast": true, "lunch": true, "dinner": true, "side": true, "snack": true, "drink": true, "dessert": true,
}

var weekdays = map[string]bool{
	"monday": true, "tuesday": true, "wednesday": true, "thursday": true, "friday": true, "saturday": true, "sunday": true,
}

// member returns the user of a row when the import has the user and the
// user is in the group.
func (b *builder) member(id ID, group uuid.UUID) (*uuid.UUID, userInfo, bool) {
	u, ok := b.users[id.UUID]
	if !ok || !id.Valid || u.group != group {
		return nil, userInfo{}, false
	}
	return id.Ptr(), u, true
}

// cleanRating returns a rating that this server accepts: from a half to 5
// in steps of a half. Mealie writes 0 for "no rating". changed says that
// the rating is not the number that Mealie had.
func cleanRating(n Number) (rating *float64, changed bool) {
	if !n.Set || n.Value <= 0 {
		return nil, false
	}
	r := math.Min(5, math.Max(0.5, math.Round(n.Value*2)/2))
	return &r, math.Abs(r-n.Value) > 1e-9
}

func (b *builder) addMarks() {
	seen := map[[2]uuid.UUID]bool{}
	for _, m := range b.d.Marks {
		recipe, ok := b.recipes[m.RecipeID.UUID]
		if !ok {
			continue
		}
		pair := [2]uuid.UUID{m.UserID.UUID, m.RecipeID.UUID}
		if _, _, known := b.member(m.UserID, recipe.group); !known || seen[pair] {
			continue
		}
		rating, changed := cleanRating(m.Rating)
		if rating == nil && !m.IsFavorite.Value {
			continue
		}
		if changed {
			b.tally("%d ratings were not a number of whole or half stars from a half to 5. Each is now the nearest rating that is.")
		}
		seen[pair] = true
		created := first(b.now, m.CreatedAt)
		b.p.Marks = append(b.p.Marks, store.ImportRecipeMarkParams{
			UserID: m.UserID.UUID, RecipeID: m.RecipeID.UUID, GroupID: recipe.group,
			Rating: rating, Favorite: m.IsFavorite.Value,
			CreatedAt: created, UpdatedAt: first(created, m.UpdatedAt),
		})
	}
}

func (b *builder) addComments() {
	seen := map[uuid.UUID]bool{}
	for _, c := range b.d.Comments {
		recipe, ok := b.recipes[c.RecipeID.UUID]
		id := newID(c.ID)
		if !ok || seen[id] {
			continue
		}
		body := strings.TrimSpace(b.rewrite(str(c.Text)))
		if body == "" {
			b.tally("%d comments had no text. They were left out.")
			continue
		}
		user, _, known := b.member(c.UserID, recipe.group)
		if !known {
			b.tally("%d comments were of a user who is not in the backup. The comments are there without a name.")
		}
		seen[id] = true
		created := first(b.now, c.CreatedAt)
		// Mealie writes the two times of a new row a moment apart. Here
		// a comment with two times shows as changed.
		updated := first(created, c.UpdatedAt)
		if updated.Sub(created) < time.Second {
			updated = created
		}
		b.p.Comments = append(b.p.Comments, store.ImportRecipeCommentParams{
			ID: id, GroupID: recipe.group, RecipeID: c.RecipeID.UUID, UserID: user, Body: body,
			CreatedAt: created, UpdatedAt: updated,
		})
	}
}

// addShareLinks plans the share links of the recipes. The id of a link
// of Mealie is the secret in its address, and it is the token here, so
// an address that a person gave away works on, with the new path. A link
// that has ended is left out.
func (b *builder) addShareLinks() {
	seen := map[uuid.UUID]bool{}
	for _, l := range b.d.ShareTokens {
		recipe, ok := b.recipes[l.RecipeID.UUID]
		if !ok || !l.ID.Valid || seen[l.ID.UUID] {
			continue
		}
		seen[l.ID.UUID] = true
		if l.ExpiresAt.IsZero() || !l.ExpiresAt.After(b.now) {
			b.tally("%d share links have ended. They were left out.")
			continue
		}
		created := first(b.now, l.CreatedAt)
		if created.After(b.now) {
			created = b.now
		}
		b.p.ShareLinks = append(b.p.ShareLinks, store.ImportRecipeShareLinkParams{
			ID: newID(l.ID), GroupID: recipe.group, RecipeID: l.RecipeID.UUID, Token: l.ID.UUID.String(),
			CreatedAt: created, ExpiresAt: l.ExpiresAt.Time,
		})
	}
}

// madeSubject reads the subject of a timeline event that Mealie made from
// the meal plan, such as "recipe.made-this-for-dinner|Ann". It captures
// the meal.
var madeSubject = regexp.MustCompile(`^recipe\.made-this-(?:for|as)-(breakfast|lunch|dinner|side|snack|drink|dessert)\|`)

// addEvents plans the timeline. In Mealie a person writes an event with
// "I made this", and Mealie writes one each day for the recipes of the
// meal plan. Both are "made" entries here. Mealie's event for a new
// recipe is not copied: the timeline here shows a new recipe by itself.
func (b *builder) addEvents() {
	type pair struct{ household, recipe uuid.UUID }
	latest := map[pair]time.Time{}
	seen := map[uuid.UUID]bool{}
	for _, e := range b.d.TimelineEvents {
		recipe, ok := b.recipes[e.RecipeID.UUID]
		id := newID(e.ID)
		if !ok || seen[id] || strings.EqualFold(trim(e.EventType), "system") {
			continue
		}
		seen[id] = true
		household := recipe.household
		user, info, known := b.member(e.UserID, recipe.group)
		if known {
			household = info.household
		} else {
			b.tally("%d timeline entries were of a user who is not in the backup. They are now entries of the household of their recipe, without a name.")
		}
		subject, message := trim(e.Subject), trim(e.Message)
		var meal *string
		switch m := madeSubject.FindStringSubmatch(subject); {
		case m != nil:
			meal = &m[1]
		case subject == "" || (known && info.fullName != "" && strings.Contains(subject, info.fullName)):
			// "Ann made this", in the language of the person.
		default:
			message = strings.TrimSpace(subject + "\n" + message)
		}
		if strings.EqualFold(trim(e.Image), "has image") {
			b.tally("%d timeline entries had a picture. The pictures were not copied.")
		}
		created := first(b.now, e.CreatedAt, e.Timestamp)
		happened := first(created, e.Timestamp)
		b.p.Events = append(b.p.Events, store.ImportRecipeEventParams{
			ID: id, GroupID: recipe.group, RecipeID: e.RecipeID.UUID, HouseholdID: household, UserID: user,
			Kind: "made", Meal: meal, Message: message,
			HappenedAt: happened, CreatedAt: created, UpdatedAt: first(created, e.UpdatedAt),
		})
		if key := (pair{household, e.RecipeID.UUID}); happened.After(latest[key]) {
			latest[key] = happened
		}
	}

	// Here the last-made date of a recipe is the date of the newest
	// "made" entry of the household. Mealie stores the date apart from
	// its events, so a date can be newer than all events.
	for _, h := range b.d.HouseholdRecipes {
		recipe, ok := b.recipes[h.RecipeID.UUID]
		if !ok || h.LastMade.IsZero() || !h.HouseholdID.Valid || b.households[h.HouseholdID.UUID] != recipe.group {
			continue
		}
		key := pair{h.HouseholdID.UUID, h.RecipeID.UUID}
		if at, has := latest[key]; has && !at.Before(h.LastMade.Add(-time.Minute)) {
			continue
		}
		latest[key] = h.LastMade.Time
		b.tally("%d recipes had a last-made date that was newer than their timeline. Each has a new timeline entry on that date.")
		b.p.Events = append(b.p.Events, store.ImportRecipeEventParams{
			ID: uuid.Must(uuid.NewV7()), GroupID: recipe.group, RecipeID: h.RecipeID.UUID, HouseholdID: h.HouseholdID.UUID,
			Kind: "made", HappenedAt: h.LastMade.Time, CreatedAt: h.LastMade.Time, UpdatedAt: h.LastMade.Time,
		})
	}
}

func (b *builder) addCookbooks() {
	rows := append([]cookbookRow(nil), b.d.Cookbooks...)
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Position.Value < rows[j].Position.Value })
	slugs := names{}
	position := map[uuid.UUID]int32{}
	for _, c := range rows {
		household := c.HouseholdID.UUID
		group, ok := b.households[household]
		if !ok || !c.ID.Valid || !c.HouseholdID.Valid {
			b.tally("%d cookbooks were not in a household of the backup. They were left out.")
			continue
		}
		name := trim(c.Name)
		if name == "" {
			name = "Cookbook"
		}
		old := strings.TrimSpace(str(c.Filter))
		text, err := translateFilter(old)
		if err != nil {
			b.warn("Cookbook %q: the import could not read its filter (%v). The cookbook now has all recipes, so give it a new filter. The filter in Mealie was: %s", name, err, old)
		}
		created := first(b.now, c.CreatedAt)
		b.p.Cookbooks = append(b.p.Cookbooks, store.ImportCookbookParams{
			ID: c.ID.UUID, GroupID: group, HouseholdID: household, Name: name,
			Slug:        slugFor(slugs, group, str(c.Slug), name, "cookbook"),
			Description: trim(c.Description), Position: position[household], IsPublic: c.Public.Value, Filter: text,
			CreatedAt: created, UpdatedAt: first(created, c.UpdatedAt),
		})
		position[household]++
	}
}

func (b *builder) addMealPlans() {
	rows := append([]mealPlanRow(nil), b.d.MealPlans...)
	sort.SliceStable(rows, func(i, j int) bool {
		a, c := rows[i], rows[j]
		if !a.Date.Equal(c.Date.Time) {
			return a.Date.Before(c.Date.Time)
		}
		if a.Position.Value != c.Position.Value {
			return a.Position.Value < c.Position.Value
		}
		return a.ID.Value < c.ID.Value
	})
	// An entry has its place among the entries of its day, or among the
	// entries for the whole week.
	type slot struct {
		household uuid.UUID
		day       time.Time
		week      bool
	}
	position := map[slot]int32{}
	// The server writes a timeline entry for a recipe of the plan when the
	// day is over. Mealie did that for the days before today, so the
	// server must not do it again.
	year, month, date := b.now.Date()
	today := time.Date(year, month, date, 0, 0, 0, 0, time.UTC)
	for _, m := range rows {
		// Mealie has the household of an entry only through its user.
		info, known := b.users[m.UserID.UUID]
		if known = known && m.UserID.Valid && (!m.GroupID.Valid || m.GroupID.UUID == info.group); !known {
			household, ok := b.firstHousehold[m.GroupID.UUID]
			if !ok {
				b.tally("%d meal plan entries were not in a group of the backup. They were left out.")
				continue
			}
			info = userInfo{group: m.GroupID.UUID, household: household}
		}
		if m.Date.IsZero() {
			b.tally("%d meal plan entries had no date. They were left out.")
			continue
		}
		var recipe *uuid.UUID
		if r, ok := b.recipes[m.RecipeID.UUID]; ok && m.RecipeID.Valid && r.group == info.group {
			recipe = m.RecipeID.Ptr()
		}
		title := trim(m.Title)
		if recipe == nil && title == "" {
			b.tally("%d meal plan entries had no title and no recipe of the backup. They were left out.")
			continue
		}
		var user *uuid.UUID
		if known {
			user = m.UserID.Ptr()
		} else {
			b.tally("%d meal plan entries were of a user who is not in the backup. They are now in the first household of the group.")
		}
		kind := strings.ToLower(trim(m.EntryType))
		if !entryTypes[kind] {
			b.tally("%d meal plan entries had a kind of meal that this server does not have. They are now dinners.")
			kind = "dinner"
		}
		day := time.Date(m.Date.Year(), m.Date.Month(), m.Date.Day(), 0, 0, 0, 0, time.UTC)
		var end *time.Time
		if !m.EndDate.IsZero() {
			last := day.AddDate(0, 0, 6)
			end = &last
		}
		scale := 1.0
		if m.RecipeScale.Set && m.RecipeScale.Value > 0 {
			scale = m.RecipeScale.Value
		}
		var logged *time.Time
		if end == nil && day.Before(today) {
			logged = &b.now
		}
		at := slot{household: info.household, day: day, week: end != nil}
		created := first(b.now, m.CreatedAt)
		b.p.MealPlanEntries = append(b.p.MealPlanEntries, store.ImportMealPlanEntryParams{
			ID: uuid.Must(uuid.NewV7()), GroupID: info.group, HouseholdID: info.household, UserID: user,
			Day: day, EndDay: end, EntryType: kind, Position: position[at],
			Title: title, Note: trim(m.Text), RecipeID: recipe, RecipeScale: scale,
			CreatedAt: created, UpdatedAt: first(created, m.UpdatedAt), MadeLoggedAt: logged,
		})
		position[at]++
	}
}

// unset reads a value of a rule that can be "unset". It returns nil for
// "every day" or "every meal". ok is false for a value that is not known.
func unset(t Text, known map[string]bool) (value *string, ok bool) {
	v := strings.ToLower(trim(t))
	switch {
	case v == "" || v == "unset":
		return nil, true
	case known[v]:
		return &v, true
	}
	return nil, false
}

func (b *builder) addMealPlanRules() {
	for _, r := range b.d.MealPlanRules {
		household := r.HouseholdID.UUID
		group, ok := b.households[household]
		weekday, dayOK := unset(r.Day, weekdays)
		kind, kindOK := unset(r.EntryType, entryTypes)
		if !ok || !r.HouseholdID.Valid || !dayOK || !kindOK {
			b.tally("%d meal plan rules were not in a household of the backup, or were for a day or a meal that this server does not have. They were left out.")
			continue
		}
		old := strings.TrimSpace(str(r.Filter))
		text, err := translateFilter(old)
		if err != nil {
			b.warn("A meal plan rule was left out, because the import could not read its filter (%v). The filter in Mealie was: %s", err, old)
			continue
		}
		if text == "" {
			b.tally("%d meal plan rules had no filter, so they did nothing. They were left out.")
			continue
		}
		created := first(b.now, r.CreatedAt)
		b.p.MealPlanRules = append(b.p.MealPlanRules, store.ImportMealPlanRuleParams{
			ID: newID(r.ID), GroupID: group, HouseholdID: household, Weekday: weekday, EntryType: kind, Filter: text,
			CreatedAt: created, UpdatedAt: first(created, r.UpdatedAt),
		})
	}
}

func (b *builder) addShoppingLists() {
	lists := map[uuid.UUID]uuid.UUID{} // list to group
	for _, l := range b.d.ShoppingLists {
		group := l.GroupID.UUID
		name := trim(l.Name)
		if name == "" {
			name = "Shopping list"
		}
		if _, twice := lists[l.ID.UUID]; twice || !l.ID.Valid {
			continue
		}
		// As a meal plan entry, a list is in the household of its user.
		user, info, known := b.member(l.UserID, group)
		household := info.household
		if !known {
			fallback, ok := b.firstHousehold[group]
			if !ok {
				b.warn("Shopping list %q was not in a group of the backup. The list was left out.", name)
				continue
			}
			b.warn("Shopping list %q is of a user who is not in the backup. The list is now in the first household of the group.", name)
			household = fallback
		}
		created := first(b.now, l.CreatedAt)
		b.p.ShoppingLists = append(b.p.ShoppingLists, store.ImportShoppingListParams{
			ID: l.ID.UUID, GroupID: group, HouseholdID: household, UserID: user, Name: name,
			CreatedAt: created, UpdatedAt: first(created, l.UpdatedAt),
		})
		lists[l.ID.UUID] = group
	}

	items := append([]shoppingListItemRow(nil), b.d.ShoppingListItems...)
	sort.SliceStable(items, func(i, j int) bool { return items[i].Position.Value < items[j].Position.Value })
	itemGroup := map[uuid.UUID]uuid.UUID{}
	itemList := map[uuid.UUID]uuid.UUID{}
	position := map[uuid.UUID]int32{}
	// here returns the id when the thing is in the group of the list.
	here := func(id ID, known map[uuid.UUID]uuid.UUID, group uuid.UUID) *uuid.UUID {
		if g, ok := known[id.UUID]; !ok || !id.Valid || g != group {
			return nil
		}
		return id.Ptr()
	}
	for _, it := range items {
		group, ok := lists[it.ListID.UUID]
		if _, twice := itemGroup[it.ID.UUID]; !ok || twice || !it.ID.Valid {
			continue
		}
		unit, food, label := here(it.UnitID, b.units, group), here(it.FoodID, b.foods, group), here(it.LabelID, b.labels, group)
		// Mealie copies the label of the food to the item. Here an item
		// without a label of its own follows the label of its food.
		if food != nil && label != nil && b.foodLabels[*food] == *label {
			label = nil
		}
		note := trim(it.Note)
		if food == nil && note == "" {
			b.tally("%d shopping list items had no food and no note. They were left out.")
			continue
		}
		created := first(b.now, it.CreatedAt)
		b.p.ShoppingListItems = append(b.p.ShoppingListItems, store.ImportShoppingListItemParams{
			ID: it.ID.UUID, ListID: it.ListID.UUID, GroupID: group, Position: position[it.ListID.UUID],
			Checked: it.Checked.Value, Quantity: amount(it.Quantity), UnitID: unit, FoodID: food, LabelID: label, Note: note,
			CreatedAt: created, UpdatedAt: first(created, it.UpdatedAt),
		})
		position[it.ListID.UUID]++
		itemGroup[it.ID.UUID] = group
		itemList[it.ID.UUID] = it.ListID.UUID
	}

	// The recipes that a person put on each list, and how many times.
	type onList struct {
		recipe uuid.UUID
		times  float64
	}
	chosen := map[uuid.UUID][]onList{}
	for _, r := range b.d.ShoppingListRecipes {
		if _, ok := lists[r.ListID.UUID]; ok && r.RecipeID.Valid && r.Quantity.Value > 0 {
			chosen[r.ListID.UUID] = append(chosen[r.ListID.UUID], onList{recipe: r.RecipeID.UUID, times: r.Quantity.Value})
		}
	}
	at := map[[2]uuid.UUID]int{}
	for _, r := range b.d.ShoppingItemRecipes {
		group, ok := itemGroup[r.ItemID.UUID]
		recipe, known := b.recipes[r.RecipeID.UUID]
		if !ok || !known || !r.RecipeID.Valid || recipe.group != group {
			continue
		}
		from, quantity, scale := r.RecipeID.UUID, amount(r.Quantity), 1.0
		if r.Scale.Set && r.Scale.Value > 0 {
			scale = r.Scale.Value
		}
		// For a recipe that is an ingredient of a recipe on the list,
		// Mealie names the ingredient recipe. Here the item names the
		// recipe that the person put on the list.
		list := chosen[itemList[r.ItemID.UUID]]
		if !slices.ContainsFunc(list, func(c onList) bool { return c.recipe == from }) {
			for _, c := range list {
				if reaches(b.uses, c.recipe, from) {
					from, quantity, scale = c.recipe, quantity*scale/c.times, c.times
					break
				}
			}
		}
		// An item has one row for a recipe here. More rows of Mealie
		// become one row with the same total.
		pair := [2]uuid.UUID{r.ItemID.UUID, from}
		if i, twice := at[pair]; twice {
			row := &b.p.ShoppingListItemRecipes[i]
			row.Quantity += quantity * scale / row.Scale
			continue
		}
		at[pair] = len(b.p.ShoppingListItemRecipes)
		b.p.ShoppingListItemRecipes = append(b.p.ShoppingListItemRecipes, store.ImportShoppingListItemRecipeParams{
			ItemID: r.ItemID.UUID, RecipeID: from, GroupID: group, Quantity: quantity, Scale: scale, Note: trim(r.Note),
		})
	}

	labels := append([]shoppingListLabelRow(nil), b.d.ShoppingListLabels...)
	sort.SliceStable(labels, func(i, j int) bool { return labels[i].Position.Value < labels[j].Position.Value })
	seen := map[[2]uuid.UUID]bool{}
	labelPosition := map[uuid.UUID]int32{}
	for _, l := range labels {
		group, ok := lists[l.ListID.UUID]
		pair := [2]uuid.UUID{l.ListID.UUID, l.LabelID.UUID}
		if !ok || seen[pair] || here(l.LabelID, b.labels, group) == nil {
			continue
		}
		seen[pair] = true
		b.p.ShoppingListLabels = append(b.p.ShoppingListLabels, store.ImportShoppingListLabelParams{
			ListID: l.ListID.UUID, LabelID: l.LabelID.UUID, GroupID: group, Position: labelPosition[l.ListID.UUID],
		})
		labelPosition[l.ListID.UUID]++
	}
}
