-- Queries of mealie-import. They write rows with the ids and the times of
-- the Mealie backup, so the API's own create queries do not fit.

-- name: ImportTargetIsEmpty :one
SELECT NOT EXISTS (SELECT 1 FROM groups);

-- name: ImportGroup :batchexec
INSERT INTO groups (id, name, slug, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5);

-- name: ImportHousehold :batchexec
INSERT INTO households (id, group_id, name, slug, private, first_day_of_week, lock_recipe_edits, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: ImportUser :batchexec
INSERT INTO users (id, group_id, household_id, email, username, full_name, password_hash, auth_method,
                   is_admin, can_manage_group, can_manage_household, can_invite, can_organize, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15);

-- name: ImportLabel :batchexec
INSERT INTO labels (id, group_id, name, color, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ImportTag :batchexec
INSERT INTO tags (id, group_id, name, slug, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ImportCategory :batchexec
INSERT INTO categories (id, group_id, name, slug, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ImportTool :batchexec
INSERT INTO tools (id, group_id, name, slug, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ImportHouseholdTool :batchexec
INSERT INTO household_tools (household_id, tool_id, group_id)
VALUES ($1, $2, $3);

-- name: ImportUnit :batchexec
INSERT INTO units (id, group_id, name, plural_name, description, abbreviation, plural_abbreviation,
                   use_abbreviation, fraction, aliases, standard_quantity, standard_unit, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14);

-- name: ImportFood :batchexec
INSERT INTO foods (id, group_id, name, plural_name, description, label_id, aliases, extras, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- name: ImportHouseholdFood :batchexec
INSERT INTO household_foods (household_id, food_id, group_id)
VALUES ($1, $2, $3);

-- name: ImportFoodSubstitution :batchexec
INSERT INTO food_substitutions (id, food_id, group_id, substitute_food_id, note, position)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ImportRecipe :batchexec
INSERT INTO recipes (id, group_id, household_id, user_id, name, slug, description,
                     prep_time, perform_time, total_time, prep_seconds, perform_seconds, total_seconds,
                     servings, yield_quantity, yield_text, source_url, nutrition, extras,
                     is_public, show_nutrition, show_assets, landscape_view, disable_comments, locked,
                     created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19,
        $20, $21, $22, $23, $24, $25, $26, $27);

-- name: ImportRecipeIngredient :batchexec
INSERT INTO recipe_ingredients (id, recipe_id, group_id, position, title, quantity, unit_id, food_id,
                                note, original_text, referenced_recipe_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11);

-- name: ImportRecipeIngredientSubstitution :batchexec
INSERT INTO recipe_ingredient_substitutions (id, ingredient_id, group_id, substitute_food_id, note, position)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ImportRecipeInstruction :batchexec
INSERT INTO recipe_instructions (id, recipe_id, position, title, summary, text, duration_seconds)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: ImportRecipeInstructionIngredient :batchexec
INSERT INTO recipe_instruction_ingredients (instruction_id, ingredient_id)
VALUES ($1, $2);

-- name: ImportRecipeNote :batchexec
INSERT INTO recipe_notes (recipe_id, position, title, text)
VALUES ($1, $2, $3, $4);

-- name: ImportRecipeTag :batchexec
INSERT INTO recipe_tags (recipe_id, tag_id, group_id)
VALUES ($1, $2, $3);

-- name: ImportRecipeCategory :batchexec
INSERT INTO recipe_categories (recipe_id, category_id, group_id)
VALUES ($1, $2, $3);

-- name: ImportRecipeTool :batchexec
INSERT INTO recipe_tools (recipe_id, tool_id, group_id)
VALUES ($1, $2, $3);

-- name: ImportRecipeImageVersion :exec
-- Unlike the API's query, this keeps the time of the last change.
UPDATE recipes SET image_version = $1 WHERE id = $2;

-- name: ImportRecipeMark :batchexec
INSERT INTO recipe_marks (user_id, recipe_id, group_id, rating, favorite, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: ImportRecipeComment :batchexec
INSERT INTO recipe_comments (id, group_id, recipe_id, user_id, body, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: ImportRecipeEvent :batchexec
INSERT INTO recipe_events (id, group_id, recipe_id, household_id, user_id, kind, meal, message,
                           happened_at, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11);

-- name: ImportCookbook :batchexec
INSERT INTO cookbooks (id, group_id, household_id, name, slug, description, position, is_public, filter,
                       created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11);

-- name: ImportMealPlanEntry :batchexec
INSERT INTO meal_plan_entries (id, group_id, household_id, user_id, day, end_day, entry_type, position,
                               title, note, recipe_id, recipe_scale, created_at, updated_at, made_logged_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15);

-- name: ImportMealPlanRule :batchexec
INSERT INTO meal_plan_rules (id, group_id, household_id, weekday, entry_type, filter, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: ImportShoppingList :batchexec
INSERT INTO shopping_lists (id, group_id, household_id, user_id, name, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: ImportShoppingListItem :batchexec
INSERT INTO shopping_list_items (id, list_id, group_id, position, checked, quantity, unit_id, food_id,
                                 label_id, note, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12);

-- name: ImportShoppingListItemRecipe :batchexec
INSERT INTO shopping_list_item_recipes (item_id, recipe_id, group_id, quantity, scale, note)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ImportShoppingListLabel :batchexec
INSERT INTO shopping_list_labels (list_id, label_id, group_id, position)
VALUES ($1, $2, $3, $4);

-- name: ImportRecipeShareLink :batchexec
INSERT INTO recipe_share_links (id, group_id, recipe_id, token, created_at, expires_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ImportRecipeAction :batchexec
INSERT INTO recipe_actions (id, group_id, household_id, kind, title, url, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: ImportWebhook :batchexec
INSERT INTO webhooks (id, group_id, household_id, name, url, enabled, run_minute, last_run_on, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- name: ImportNotifier :batchexec
INSERT INTO notifiers (id, group_id, household_id, name, url, enabled, events, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);
