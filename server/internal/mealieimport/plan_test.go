package mealieimport

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// uid makes a readable id: kind 0xa1 and number 2 give ...00a100000002.
func uid(kind, n int) string { return fmt.Sprintf("00000000-0000-0000-0000-%04x%08x", kind, n) }

func parse(s string) uuid.UUID { return uuid.MustParse(s) }

const (
	kGroup = iota + 0xa0
	kHousehold
	kUser
	kLabel
	kTag
	kCategory
	kTool
	kUnit
	kFood
	kRecipe
	kStep
	kRef
)

type row = map[string]any

// stubFiles says which files the test backup has.
type stubFiles struct {
	images map[uuid.UUID]bool
	assets map[assetKey]bool
}

func (s stubFiles) hasImage(recipe uuid.UUID) bool { return s.images[recipe] }
func (s stubFiles) hasAsset(recipe uuid.UUID, fileName string) bool {
	return s.assets[assetKey{recipe: recipe, fileName: fileName}]
}

// hash has the form of a bcrypt hash. It is the hash of no password.
const hash = "$2b$12$abcdefghijklmnopqrstuuABCDEFGHIJKLMNOPQRSTUVWXYZ01234"

func testDump(t *testing.T) *dump {
	t.Helper()
	g1, g2 := uid(kGroup, 1), uid(kGroup, 2)
	h1, h2, h3 := uid(kHousehold, 1), uid(kHousehold, 2), uid(kHousehold, 3)
	u1, u2 := uid(kUser, 1), uid(kUser, 2)
	r1, r2, r3, r4, r5 := uid(kRecipe, 1), uid(kRecipe, 2), uid(kRecipe, 3), uid(kRecipe, 4), uid(kRecipe, 5)
	f1, f2, f3 := uid(kFood, 1), uid(kFood, 2), uid(kFood, 3)
	tables := map[string][]row{
		"alembic_version": {{"version_num": SupportedVersion}},
		"groups": {
			{"id": g1, "name": "Home", "slug": "home", "created_at": "2020-01-01T10:00:00"},
			{"id": g2, "name": "Home", "slug": "Home!"},
		},
		"households": {
			{"id": h2, "group_id": g1, "name": "Family ", "slug": "family", "created_at": "2021-01-01T10:00:00"},
			{"id": h1, "group_id": g1, "name": "Family", "slug": "family", "created_at": "2020-01-01T10:00:00"},
			{"id": h3, "group_id": g2, "name": "Others", "slug": "others", "created_at": "2022-01-01T10:00:00"},
			{"id": uid(kHousehold, 4), "group_id": uid(kGroup, 9), "name": "Lost", "slug": "lost"},
		},
		"household_preferences": {
			{"household_id": h2, "private_household": false, "first_day_of_week": 9, "lock_recipe_edits_from_other_households": false},
			{"household_id": h3, "private_household": true, "first_day_of_week": 1, "lock_recipe_edits_from_other_households": true},
		},
		"users": {
			{"id": u1, "group_id": g1, "household_id": h1, "email": "ben@example.com", "username": "ben", "full_name": "Ben",
				"password": hash, "auth_method": "MEALIE", "admin": true, "can_manage": true, "can_organize": true},
			{"id": u2, "group_id": g1, "household_id": h2, "email": "Anna@Example.com", "username": "Anna Maria",
				"password": hash, "auth_method": "LDAP"},
			{"id": uid(kUser, 3), "group_id": g1, "household_id": h1, "email": "anna@example.com", "username": "anna2", "password": hash},
			{"id": uid(kUser, 4), "group_id": g1, "household_id": h1, "email": nil, "username": "nomail", "password": hash},
			{"id": uid(kUser, 5), "group_id": g1, "household_id": h3, "email": "carl@example.com", "username": "BEN",
				"password": "plain", "auth_method": "Mealie", "can_invite": 1},
		},
		"multi_purpose_labels": {
			{"id": uid(kLabel, 1), "group_id": g1, "name": "Dairy", "color": "#abc"},
			{"id": uid(kLabel, 2), "group_id": g1, "name": "Dairy", "color": "red"},
			{"id": uid(kLabel, 3), "group_id": g2, "name": "Dairy", "color": "#11223344"},
		},
		"tags": {
			{"id": uid(kTag, 1), "group_id": g1, "name": "Quick", "slug": "quick"},
			{"id": uid(kTag, 2), "group_id": g1, "name": "Quick!", "slug": "quick"},
			{"id": uid(kTag, 3), "group_id": g1, "name": "Été", "slug": ""},
			{"id": uid(kTag, 4), "group_id": g1, "name": nil, "slug": "x"},
		},
		"categories": {{"id": uid(kCategory, 1), "group_id": g1, "name": "Dinner", "slug": "dinner"}},
		"tools":      {{"id": uid(kTool, 1), "group_id": g1, "name": "Whisk", "slug": "whisk", "on_hand": false}},
		"households_to_tools": {
			{"household_id": h1, "tool_id": uid(kTool, 1)},
			{"household_id": h1, "tool_id": uid(kTool, 1)},
			{"household_id": h3, "tool_id": uid(kTool, 1)},
		},
		"ingredient_units": {
			{"id": uid(kUnit, 1), "group_id": g1, "name": "cup", "plural_name": "cups", "abbreviation": "c", "fraction": true,
				"use_abbreviation": false, "standard_quantity": 1.0, "standard_unit": "cup"},
			{"id": uid(kUnit, 2), "group_id": g1, "name": "smidgen", "fraction": nil, "standard_quantity": 0, "standard_unit": "gram"},
			{"id": uid(kUnit, 3), "group_id": g1, "name": "mile", "fraction": false, "standard_quantity": 2, "standard_unit": "furlong"},
			{"id": uid(kUnit, 4), "group_id": g2, "name": "cup"},
		},
		"ingredient_units_aliases": {
			{"unit_id": uid(kUnit, 1), "name": "Cup"}, {"unit_id": uid(kUnit, 1), "name": "c."},
			{"unit_id": uid(kUnit, 1), "name": "c."}, {"unit_id": uid(kUnit, 1), "name": " "},
		},
		"ingredient_foods": {
			{"id": f1, "group_id": g1, "name": "butter", "plural_name": nil, "description": "", "label_id": uid(kLabel, 1), "on_hand": true},
			{"id": f2, "group_id": g1, "name": "margarine", "label_id": uid(kLabel, 3)},
			{"id": f3, "group_id": g2, "name": "salt"},
			{"id": uid(kFood, 4), "group_id": g1, "name": "  "},
		},
		"ingredient_foods_aliases": {{"food_id": f1, "name": "oleo"}},
		"ingredient_food_extras":   {{"ingredient_food_id": f1, "key_name": "aisle", "value": "7"}},
		"households_to_ingredient_foods": {
			{"household_id": h1, "food_id": f1}, {"household_id": h3, "food_id": f1},
		},
		"ingredient_foods_substitutions": {
			{"id": uid(0xb0, 2), "food_id": f1, "substitute_food_id": f2, "note": "for baking", "position": 1},
			{"id": uid(0xb0, 1), "food_id": f1, "substitute_food_id": nil, "note": "oil", "position": 0},
			{"id": uid(0xb0, 3), "food_id": f1, "substitute_food_id": f2, "note": "again", "position": 2},
			{"id": uid(0xb0, 4), "food_id": f1, "substitute_food_id": f1, "note": "itself", "position": 3},
			{"id": uid(0xb0, 5), "food_id": f1, "substitute_food_id": f3, "note": "", "position": 4},
		},
		"recipes": {
			{"id": r1, "group_id": g1, "user_id": u1, "name": "Soup", "slug": "soup", "description": "Warm.\x00",
				"total_time": "1 hour", "prep_time": "15 min", "prep_time_seconds": 900, "recipe_servings": -2,
				"recipe_yield_quantity": 1.5, "recipe_yield": "litres", "org_url": "https://example.com/soup",
				"created_at": "2024-03-01T08:00:00", "date_updated": "2024-04-01T08:00:00", "update_at": "2025-01-01T00:00:00"},
			{"id": r2, "group_id": g1, "user_id": nil, "name": "Stock", "slug": "Stock Pot", "date_added": "2023-05-05"},
			{"id": r3, "group_id": g1, "user_id": u2, "name": "", "slug": "soup"},
			{"id": r4, "group_id": uid(kGroup, 9), "user_id": u1, "name": "Lost", "slug": "lost"},
			{"id": r5, "group_id": g2, "user_id": u1, "name": "Elsewhere", "slug": "elsewhere"},
		},
		"recipe_settings": {
			{"recipe_id": r1, "public": true, "show_nutrition": true, "show_assets": true, "landscape_view": false,
				"disable_comments": false, "locked": true},
		},
		"recipe_nutrition": {{"recipe_id": r1, "calories": "250", "fat_content": " ", "protein_content": 4.5}},
		"api_extras":       {{"recipee_id": r1, "key_name": "source", "value": "grandma"}},
		"recipes_ingredients": {
			{"id": 1, "recipe_id": r1, "position": 1, "title": "Base", "quantity": 1.5, "unit_id": uid(kUnit, 1), "food_id": f1,
				"reference_id": uid(kRef, 1), "original_text": "1 1/2 cups butter"},
			{"id": 2, "recipe_id": r1, "position": 0, "quantity": 0, "food_id": f3, "note": "salt", "reference_id": uid(kRef, 2)},
			{"id": 3, "recipe_id": r1, "position": 1, "quantity": 0.5, "referenced_recipe_id": r2},
			{"id": 4, "recipe_id": r2, "position": nil, "reference_id": uid(kRef, 1), "referenced_recipe_id": r1},
			{"id": 5, "recipe_id": r2, "position": nil, "referenced_recipe_id": r2},
			{"id": 6, "recipe_id": r3, "position": 0, "unit_id": uid(kUnit, 9), "referenced_recipe_id": r5},
			{"id": 7, "recipe_id": r4, "position": 0, "note": "lost"},
		},
		"recipes_ingredients_substitutions": {
			{"id": uid(0xb1, 1), "ingredient_id": 1, "substitute_food_id": f2, "note": "vegan", "position": 0},
			{"id": uid(0xb1, 2), "ingredient_id": 1, "substitute_food_id": f1, "note": "", "position": 1},
			{"id": uid(0xb1, 3), "ingredient_id": 99, "substitute_food_id": f2, "note": "", "position": 0},
		},
		"recipe_instructions": {
			{"id": uid(kStep, 1), "recipe_id": r1, "position": 2, "text": "Second", "title": nil, "duration_seconds": 60},
			{"id": uid(kStep, 2), "recipe_id": r1, "position": 1, "title": "Start",
				"text": "First <img src=\"/api/media/recipes/" + r1 + "/assets/step photo.png\" width=\"100%\"/>"},
			{"id": uid(kStep, 3), "recipe_id": r4, "position": 0, "text": "Lost"},
			{"id": uid(kStep, 4), "recipe_id": r2, "position": 0, "text": "Simmer", "duration_seconds": -5},
		},
		"recipe_ingredient_ref_link": {
			{"instruction_id": uid(kStep, 1), "reference_id": uid(kRef, 1)},
			{"instruction_id": uid(kStep, 1), "reference_id": uid(kRef, 1)},
			{"instruction_id": uid(kStep, 4), "reference_id": uid(kRef, 1)},
			{"instruction_id": uid(kStep, 1), "reference_id": uid(kRef, 9)},
			{"instruction_id": uid(kStep, 2), "reference_id": uid(kRef, 2)},
		},
		"notes": {
			{"id": 2, "recipe_id": r1, "title": "B", "text": "second"},
			{"id": 1, "recipe_id": r1, "title": "A", "text": "first"},
			{"id": 3, "recipe_id": r1, "title": "", "text": " "},
		},
		"recipe_assets": {
			{"id": 1, "recipe_id": r1, "name": "Card", "file_name": "card.pdf"},
			{"id": 2, "recipe_id": r1, "name": "", "file_name": "step photo.png"},
			{"id": 3, "recipe_id": r1, "name": "Gone", "file_name": "gone.pdf"},
			{"id": 4, "recipe_id": r4, "name": "Lost", "file_name": "card.pdf"},
		},
		"recipes_to_tags": {
			{"recipe_id": r1, "tag_id": uid(kTag, 1)}, {"recipe_id": r1, "tag_id": uid(kTag, 1)},
			{"recipe_id": r1, "tag_id": uid(kTag, 9)},
		},
		"recipes_to_categories": {{"recipe_id": r1, "category_id": uid(kCategory, 1)}},
		"recipes_to_tools": {
			{"recipe_id": r1, "tool_id": uid(kTool, 1)}, {"recipe_id": r5, "tool_id": uid(kTool, 1)},
		},
		"recipe_comments": {{"id": uid(0xc0, 1)}, {"id": uid(0xc0, 2)}},
		"cookbooks":       {{"id": uid(0xc1, 1)}},
		"server_tasks":    {{"id": 1}, {"id": 2}, {"id": 3}},
		"shopping_lists":  {},
	}
	raw, err := json.Marshal(tables)
	if err != nil {
		t.Fatal(err)
	}
	d, err := parseDump(raw)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func hasWarning(p *Plan, parts ...string) bool {
	for _, w := range p.Warnings {
		all := true
		for _, part := range parts {
			all = all && strings.Contains(w, part)
		}
		if all {
			return true
		}
	}
	return false
}

func TestBuild(t *testing.T) {
	d := testDump(t)
	r1, r2, r3, r5 := parse(uid(kRecipe, 1)), parse(uid(kRecipe, 2)), parse(uid(kRecipe, 3)), parse(uid(kRecipe, 5))
	h1, h2, h3 := parse(uid(kHousehold, 1)), parse(uid(kHousehold, 2)), parse(uid(kHousehold, 3))
	f1, f2 := parse(uid(kFood, 1)), parse(uid(kFood, 2))
	files := stubFiles{
		images: map[uuid.UUID]bool{r1: true, parse(uid(kRecipe, 4)): true},
		assets: map[assetKey]bool{{recipe: r1, fileName: "card.pdf"}: true, {recipe: r1, fileName: "step photo.png"}: true},
	}
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	p := build(d, files, now)

	t.Run("groups and households", func(t *testing.T) {
		if len(p.Groups) != 2 || p.Groups[0].Name != "Home" || p.Groups[1].Name != "Home (2)" || p.Groups[1].Slug != "home-2" {
			t.Errorf("groups: %+v", p.Groups)
		}
		if !p.Groups[1].CreatedAt.Equal(now) {
			t.Errorf("a group without a time gets the time of the import: %v", p.Groups[1].CreatedAt)
		}
		if len(p.Households) != 3 {
			t.Fatalf("households: %+v", p.Households)
		}
		// The oldest household is first.
		first, second := p.Households[0], p.Households[1]
		if first.ID != h1 || first.Name != "Family" || first.Slug != "family" || !first.Private || !first.LockRecipeEdits {
			t.Errorf("first household: %+v", first)
		}
		if second.ID != h2 || second.Name != "Family (2)" || second.Slug != "family-2" || second.Private || second.LockRecipeEdits || second.FirstDayOfWeek != 0 {
			t.Errorf("second household: %+v", second)
		}
		if p.Households[2].FirstDayOfWeek != 1 {
			t.Errorf("third household: %+v", p.Households[2])
		}
		if !hasWarning(p, "1 households were not in a group") {
			t.Errorf("warnings: %q", p.Warnings)
		}
	})

	t.Run("users", func(t *testing.T) {
		if len(p.Users) != 3 {
			t.Fatalf("users: %+v", p.Users)
		}
		ben, anna, carl := p.Users[0], p.Users[1], p.Users[2]
		if ben.Username != "ben" || ben.PasswordHash == nil || *ben.PasswordHash != hash || !ben.IsAdmin || !ben.CanManageGroup || !ben.CanOrganize || ben.CanInvite {
			t.Errorf("ben: %+v", ben)
		}
		if anna.Username != "Anna-Maria" || anna.AuthMethod != "ldap" || anna.PasswordHash != nil || anna.HouseholdID != h2 {
			t.Errorf("anna: %+v", anna)
		}
		if carl.Username != "BEN-2" || carl.HouseholdID != h1 || carl.PasswordHash != nil || carl.AuthMethod != "password" || !carl.CanInvite {
			t.Errorf("carl: %+v", carl)
		}
		for _, want := range [][]string{
			{"Anna@Example.com", `"Anna Maria" is now "Anna-Maria"`, "only letters"}, {"Anna@Example.com", "LDAP"},
			{"carl@example.com", `"BEN" is now "BEN-2"`, "another user has that username"},
			{"Two users have the email address", "anna@example.com"}, {"nomail", "no email address"},
			{"carl@example.com", "first household"}, {"carl@example.com", "Forgot password"},
		} {
			if !hasWarning(p, want...) {
				t.Errorf("no warning with %q in %q", want, p.Warnings)
			}
		}
	})

	t.Run("labels, tags and tools", func(t *testing.T) {
		if len(p.Labels) != 3 || p.Labels[0].Color != "#aabbcc" || p.Labels[1].Name != "Dairy (2)" || p.Labels[1].Color != defaultColor ||
			p.Labels[2].Name != "Dairy" || p.Labels[2].Color != "#112233" {
			t.Errorf("labels: %+v", p.Labels)
		}
		if len(p.Tags) != 3 || p.Tags[0].Slug != "quick" || p.Tags[1].Slug != "quick-2" || p.Tags[2].Slug != "ete" {
			t.Errorf("tags: %+v", p.Tags)
		}
		if len(p.Categories) != 1 || len(p.Tools) != 1 || len(p.HouseholdTools) != 1 || p.HouseholdTools[0].HouseholdID != h1 {
			t.Errorf("categories %+v, tools %+v, household tools %+v", p.Categories, p.Tools, p.HouseholdTools)
		}
	})

	t.Run("units and foods", func(t *testing.T) {
		if len(p.Units) != 4 {
			t.Fatalf("units: %+v", p.Units)
		}
		cup, smidgen, mile := p.Units[0], p.Units[1], p.Units[2]
		if cup.StandardUnit == nil || *cup.StandardUnit != "cup" || *cup.StandardQuantity != 1 || fmt.Sprint(cup.Aliases) != "[c.]" || !cup.Fraction {
			t.Errorf("cup: %+v", cup)
		}
		if smidgen.StandardUnit != nil || smidgen.StandardQuantity != nil || !smidgen.Fraction || smidgen.Aliases == nil {
			t.Errorf("smidgen: %+v", smidgen)
		}
		if mile.StandardUnit != nil || mile.Fraction {
			t.Errorf("mile: %+v", mile)
		}
		if len(p.Foods) != 3 {
			t.Fatalf("foods: %+v", p.Foods)
		}
		butter, margarine := p.Foods[0], p.Foods[1]
		if butter.LabelID == nil || string(butter.Extras) != `{"aisle":"7"}` || fmt.Sprint(butter.Aliases) != "[oleo]" {
			t.Errorf("butter: %+v", butter)
		}
		if margarine.LabelID != nil || string(margarine.Extras) != "{}" {
			t.Errorf("margarine has a label of another group: %+v", margarine)
		}
		if len(p.HouseholdFoods) != 1 || p.HouseholdFoods[0].HouseholdID != h1 {
			t.Errorf("household foods: %+v", p.HouseholdFoods)
		}
		if len(p.FoodSubstitutions) != 3 {
			t.Fatalf("food substitutions: %+v", p.FoodSubstitutions)
		}
		oil, baking, itself := p.FoodSubstitutions[0], p.FoodSubstitutions[1], p.FoodSubstitutions[2]
		if oil.Note != "oil" || oil.SubstituteFoodID != nil || oil.Position != 0 ||
			baking.SubstituteFoodID == nil || *baking.SubstituteFoodID != f2 || baking.Position != 1 ||
			itself.SubstituteFoodID != nil || itself.Note != "itself" || itself.Position != 2 {
			t.Errorf("food substitutions: %+v", p.FoodSubstitutions)
		}
		if !hasWarning(p, "2 substitutions of foods") || !hasWarning(p, "1 foods had no name") {
			t.Errorf("warnings: %q", p.Warnings)
		}
	})

	t.Run("recipes", func(t *testing.T) {
		if len(p.Recipes) != 4 {
			t.Fatalf("recipes: %+v", p.Recipes)
		}
		soup, stock, unnamed, elsewhere := p.Recipes[0], p.Recipes[1], p.Recipes[2], p.Recipes[3]
		if soup.HouseholdID != h1 || soup.UserID == nil || soup.Slug != "soup" || soup.Description != "Warm." ||
			soup.TotalSeconds == nil || *soup.TotalSeconds != 3600 || soup.PrepSeconds == nil || *soup.PrepSeconds != 900 ||
			soup.PerformSeconds != nil || soup.Servings != 0 || soup.YieldQuantity != 1.5 || soup.YieldText != "litres" ||
			!soup.IsPublic || !soup.ShowNutrition || !soup.ShowAssets || !soup.Locked || soup.DisableComments {
			t.Errorf("soup: %+v", soup)
		}
		if string(soup.Nutrition) != `{"calories":"250","proteinContent":"4.5"}` || string(soup.Extras) != `{"source":"grandma"}` {
			t.Errorf("soup documents: %s %s", soup.Nutrition, soup.Extras)
		}
		if soup.CreatedAt.Format(time.DateOnly) != "2024-03-01" || soup.UpdatedAt.Format(time.DateOnly) != "2024-04-01" {
			t.Errorf("soup times: %v %v", soup.CreatedAt, soup.UpdatedAt)
		}
		if stock.HouseholdID != h1 || stock.UserID != nil || stock.Slug != "stock" || stock.IsPublic ||
			stock.CreatedAt.Format(time.DateOnly) != "2023-05-05" || string(stock.Nutrition) != "{}" {
			t.Errorf("stock: %+v", stock)
		}
		if unnamed.Name != "Recipe without a name" || unnamed.Slug != "soup-2" || unnamed.HouseholdID != h2 {
			t.Errorf("recipe without a name: %+v", unnamed)
		}
		if elsewhere.ID != r5 || elsewhere.HouseholdID != h3 || elsewhere.UserID != nil {
			t.Errorf("a recipe whose owner is in another group: %+v", elsewhere)
		}
		for _, want := range [][]string{
			{`"Lost"`, "left out"}, {`"Stock"`, "no owner"}, {`"Stock"`, `"Stock Pot" is now "stock"`},
			{`"Recipe without a name"`, `"soup" is now "soup-2"`},
		} {
			if !hasWarning(p, want...) {
				t.Errorf("no warning with %q in %q", want, p.Warnings)
			}
		}
		if len(p.Images) != 1 || p.Images[0].RecipeID != r1 {
			t.Errorf("images: %+v", p.Images)
		}
	})

	t.Run("ingredients", func(t *testing.T) {
		byRecipe := map[uuid.UUID][]int{}
		for i, ing := range p.Ingredients {
			if int(ing.Position) != len(byRecipe[ing.RecipeID]) {
				t.Errorf("position of line %d of recipe %s: %d", len(byRecipe[ing.RecipeID]), ing.RecipeID, ing.Position)
			}
			byRecipe[ing.RecipeID] = append(byRecipe[ing.RecipeID], i)
		}
		if len(byRecipe[r1]) != 3 || len(byRecipe[r2]) != 2 || len(byRecipe[r3]) != 1 || len(p.Ingredients) != 6 {
			t.Fatalf("ingredients: %+v", p.Ingredients)
		}
		salt, butter, stock := p.Ingredients[byRecipe[r1][0]], p.Ingredients[byRecipe[r1][1]], p.Ingredients[byRecipe[r1][2]]
		if salt.Note != "salt" || salt.Quantity != nil || salt.FoodID != nil {
			t.Errorf("a quantity of 0 and a food of another group: %+v", salt)
		}
		if butter.Title != "Base" || butter.Quantity == nil || *butter.Quantity != 1.5 || butter.UnitID == nil || butter.FoodID == nil || *butter.FoodID != f1 ||
			butter.OriginalText != "1 1/2 cups butter" {
			t.Errorf("butter: %+v", butter)
		}
		// Stock uses soup, so soup cannot also use stock.
		usesSoup := p.Ingredients[byRecipe[r2][0]]
		if usesSoup.ReferencedRecipeID == nil || *usesSoup.ReferencedRecipeID != r1 || stock.ReferencedRecipeID != nil || *stock.Quantity != 0.5 {
			t.Errorf("recipes as ingredients: %+v %+v", usesSoup, stock)
		}
		if p.Ingredients[byRecipe[r2][1]].ReferencedRecipeID != nil {
			t.Errorf("a recipe uses itself: %+v", p.Ingredients[byRecipe[r2][1]])
		}
		other := p.Ingredients[byRecipe[r3][0]]
		if other.UnitID != nil || other.ReferencedRecipeID != nil {
			t.Errorf("unit and recipe that are not in the group: %+v", other)
		}
		for _, want := range [][]string{
			{`"Soup" used itself`, `"Stock"`}, {`"Stock" used itself`}, {"1 ingredient lines named a food"},
			{"1 ingredient lines named a unit"}, {"1 ingredient lines used a recipe"}, {"1 substitutions of ingredient lines"},
		} {
			if !hasWarning(p, want...) {
				t.Errorf("no warning with %q in %q", want, p.Warnings)
			}
		}
		if len(p.IngredientSubstitutions) != 1 || p.IngredientSubstitutions[0].IngredientID != butter.ID || p.IngredientSubstitutions[0].Note != "vegan" {
			t.Errorf("ingredient substitutions: %+v", p.IngredientSubstitutions)
		}

		// Steps: in order, and linked to the lines of their own recipe.
		if len(p.Instructions) != 3 {
			t.Fatalf("steps: %+v", p.Instructions)
		}
		var first, second, simmer int
		for i, s := range p.Instructions {
			switch s.ID {
			case parse(uid(kStep, 2)):
				first = i
			case parse(uid(kStep, 1)):
				second = i
			case parse(uid(kStep, 4)):
				simmer = i
			}
		}
		if p.Instructions[first].Position != 0 || p.Instructions[second].Position != 1 || *p.Instructions[second].DurationSeconds != 60 ||
			p.Instructions[simmer].DurationSeconds != nil || p.Instructions[first].Title != "Start" {
			t.Errorf("steps: %+v", p.Instructions)
		}
		links := map[uuid.UUID][]uuid.UUID{}
		for _, l := range p.InstructionIngredients {
			links[l.InstructionID] = append(links[l.InstructionID], l.IngredientID)
		}
		if got := links[parse(uid(kStep, 1))]; len(got) != 1 || got[0] != butter.ID {
			t.Errorf("links of the second step: %v", got)
		}
		if got := links[parse(uid(kStep, 2))]; len(got) != 1 || got[0] != salt.ID {
			t.Errorf("links of the first step: %v", got)
		}
		if got := links[parse(uid(kStep, 4))]; len(got) != 1 || got[0] != usesSoup.ID {
			t.Errorf("the same reference id in two recipes: %v", got)
		}

		// The image of the step points at the imported file.
		if len(p.Assets) != 2 || p.Assets[0].Name != "Card" || p.Assets[1].Name != "step photo.png" || p.Assets[1].SourceName != "step photo.png" {
			t.Fatalf("assets: %+v", p.Assets)
		}
		want := "First ![](/api/v1/recipes/" + r1.String() + "/assets/" + p.Assets[1].ID.String() + ")"
		if got := p.Instructions[first].Text; got != want {
			t.Errorf("step text:\n got %q\nwant %q", got, want)
		}
		if !hasWarning(p, `"Soup"`, `"gone.pdf"`) {
			t.Errorf("warnings: %q", p.Warnings)
		}
	})

	t.Run("notes and organizers", func(t *testing.T) {
		if len(p.Notes) != 2 || p.Notes[0].Title != "A" || p.Notes[0].Position != 0 || p.Notes[1].Title != "B" || p.Notes[1].Position != 1 {
			t.Errorf("notes: %+v", p.Notes)
		}
		if len(p.RecipeTags) != 1 || len(p.RecipeCategories) != 1 || len(p.RecipeTools) != 1 || p.RecipeTools[0].RecipeID != r1 {
			t.Errorf("tags %+v, categories %+v, tools %+v", p.RecipeTags, p.RecipeCategories, p.RecipeTools)
		}
	})

	t.Run("not imported", func(t *testing.T) {
		if fmt.Sprint(p.NotImported) != "[{recipe comments 2} {cookbooks 1}]" {
			t.Errorf("not imported: %v", p.NotImported)
		}
	})
}

func TestCleanUsername(t *testing.T) {
	for in, want := range map[string]string{
		"Anna Maria": "Anna-Maria", "  ben  ": "ben", "j@n": "j-n", "å": "fallback", "": "fallback",
		"a..b__c--d": "a..b__c--d", strings.Repeat("x", 80): strings.Repeat("x", 64), "名前 太郎": "fallback",
	} {
		if got := cleanUsername(in, "fallback@example.com"); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
	if got := cleanUsername("?", "?@example.com"); got != "user" {
		t.Errorf("no usable name: %q", got)
	}
}
