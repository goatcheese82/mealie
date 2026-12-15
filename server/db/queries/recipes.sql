-- name: GetRecipe :one
SELECT * FROM recipes WHERE id = $1 AND group_id = $2;

-- name: GetRecipeBySlug :one
SELECT * FROM recipes WHERE slug = $1 AND group_id = $2;

-- name: ListRecipeSlugs :many
-- The slugs in the group that are @slug or @slug with a number suffix.
SELECT slug FROM recipes
WHERE group_id = @group_id AND id <> @except_id
  AND (slug = @slug::text OR slug LIKE @slug::text || '-%');

-- name: CreateRecipe :one
INSERT INTO recipes (
    group_id, household_id, user_id, name, slug, description,
    prep_time, perform_time, total_time, prep_seconds, perform_seconds, total_seconds,
    servings, yield_quantity, yield_text, source_url, nutrition, extras,
    is_public, show_nutrition, show_assets, landscape_view, disable_comments, locked
) VALUES (
    @group_id, @household_id, @user_id, @name, @slug, @description,
    @prep_time, @perform_time, @total_time, @prep_seconds, @perform_seconds, @total_seconds,
    @servings, @yield_quantity, @yield_text, @source_url, @nutrition, @extras,
    @is_public, @show_nutrition, @show_assets, @landscape_view, @disable_comments, @locked
)
RETURNING *;

-- name: UpdateRecipe :one
UPDATE recipes SET
    name = @name, slug = @slug, description = @description,
    prep_time = @prep_time, perform_time = @perform_time, total_time = @total_time,
    prep_seconds = @prep_seconds, perform_seconds = @perform_seconds, total_seconds = @total_seconds,
    servings = @servings, yield_quantity = @yield_quantity, yield_text = @yield_text,
    source_url = @source_url, nutrition = @nutrition, extras = @extras,
    is_public = @is_public, show_nutrition = @show_nutrition, show_assets = @show_assets,
    landscape_view = @landscape_view, disable_comments = @disable_comments, locked = @locked,
    updated_at = now()
WHERE id = @id AND group_id = @group_id
RETURNING *;

-- name: LockRecipeForUpdate :one
-- Serializes writers of one recipe.
SELECT * FROM recipes WHERE id = $1 AND group_id = $2 FOR UPDATE;

-- name: DeleteRecipe :execrows
DELETE FROM recipes WHERE id = $1 AND group_id = $2;

-- name: HouseholdLocksRecipeEdits :one
SELECT lock_recipe_edits FROM households WHERE id = $1 AND group_id = $2;

-- name: ListRecipeIngredients :many
SELECT i.id, i.position, i.title, i.quantity, i.note, i.original_text,
       i.unit_id, u.name AS unit_name, u.plural_name AS unit_plural_name,
       u.abbreviation AS unit_abbreviation, u.plural_abbreviation AS unit_plural_abbreviation,
       u.use_abbreviation AS unit_use_abbreviation, u.fraction AS unit_fraction,
       i.food_id, f.name AS food_name, f.plural_name AS food_plural_name, f.label_id AS food_label_id,
       i.referenced_recipe_id, r.name AS referenced_name, r.slug AS referenced_slug
FROM recipe_ingredients i
LEFT JOIN units u ON u.id = i.unit_id
LEFT JOIN foods f ON f.id = i.food_id
LEFT JOIN recipes r ON r.id = i.referenced_recipe_id
WHERE i.recipe_id = $1
ORDER BY i.position;

-- name: ListRecipeIngredientIDs :many
SELECT id FROM recipe_ingredients WHERE recipe_id = $1;

-- name: ListRecipeInstructions :many
SELECT * FROM recipe_instructions WHERE recipe_id = $1 ORDER BY position;

-- name: ListRecipeInstructionIDs :many
SELECT id FROM recipe_instructions WHERE recipe_id = $1;

-- name: ListRecipeInstructionLinks :many
SELECT l.instruction_id, l.ingredient_id
FROM recipe_instruction_ingredients l
JOIN recipe_instructions s ON s.id = l.instruction_id
JOIN recipe_ingredients i ON i.id = l.ingredient_id
WHERE s.recipe_id = $1
ORDER BY i.position;

-- name: ListRecipeNotes :many
SELECT * FROM recipe_notes WHERE recipe_id = $1 ORDER BY position;

-- name: ListRecipeTags :many
SELECT x.recipe_id, t.id, t.name, t.slug
FROM recipe_tags x JOIN tags t ON t.id = x.tag_id
WHERE x.recipe_id = ANY(@recipe_ids::uuid[])
ORDER BY search_norm(t.name), t.id;

-- name: ListRecipeCategories :many
SELECT x.recipe_id, t.id, t.name, t.slug
FROM recipe_categories x JOIN categories t ON t.id = x.category_id
WHERE x.recipe_id = ANY(@recipe_ids::uuid[])
ORDER BY search_norm(t.name), t.id;

-- name: ListRecipeTools :many
SELECT x.recipe_id, t.id, t.name, t.slug
FROM recipe_tools x JOIN tools t ON t.id = x.tool_id
WHERE x.recipe_id = ANY(@recipe_ids::uuid[])
ORDER BY search_norm(t.name), t.id;

-- name: DeleteRecipeIngredients :exec
DELETE FROM recipe_ingredients WHERE recipe_id = $1;

-- name: DeleteRecipeInstructions :exec
DELETE FROM recipe_instructions WHERE recipe_id = $1;

-- name: DeleteRecipeNotes :exec
DELETE FROM recipe_notes WHERE recipe_id = $1;

-- name: DeleteRecipeTags :exec
DELETE FROM recipe_tags WHERE recipe_id = $1;

-- name: DeleteRecipeCategories :exec
DELETE FROM recipe_categories WHERE recipe_id = $1;

-- name: DeleteRecipeTools :exec
DELETE FROM recipe_tools WHERE recipe_id = $1;

-- name: InsertRecipeIngredients :exec
INSERT INTO recipe_ingredients (
    id, recipe_id, group_id, position, title, quantity, unit_id, food_id, note, original_text, referenced_recipe_id
)
SELECT s.id, @recipe_id, @group_id, s.position, s.title, s.quantity, s.unit_id, s.food_id, s.note,
       s.original_text, s.referenced_recipe_id
FROM jsonb_to_recordset(@rows::jsonb) AS s(
    id uuid, position int, title text, quantity double precision, unit_id uuid, food_id uuid,
    note text, original_text text, referenced_recipe_id uuid
);

-- name: InsertRecipeInstructions :exec
INSERT INTO recipe_instructions (id, recipe_id, position, title, summary, text, duration_seconds)
SELECT s.id, @recipe_id, s.position, s.title, s.summary, s.text, s.duration_seconds
FROM jsonb_to_recordset(@rows::jsonb) AS s(
    id uuid, position int, title text, summary text, text text, duration_seconds int
);

-- name: InsertRecipeInstructionLinks :exec
INSERT INTO recipe_instruction_ingredients (instruction_id, ingredient_id)
SELECT s.instruction_id, s.ingredient_id
FROM jsonb_to_recordset(@rows::jsonb) AS s(instruction_id uuid, ingredient_id uuid)
ON CONFLICT DO NOTHING;

-- name: InsertRecipeNotes :exec
INSERT INTO recipe_notes (recipe_id, position, title, text)
SELECT @recipe_id, s.position, s.title, s.text
FROM jsonb_to_recordset(@rows::jsonb) AS s(position int, title text, text text);

-- name: InsertRecipeTags :exec
INSERT INTO recipe_tags (recipe_id, tag_id, group_id)
SELECT @recipe_id, x, @group_id FROM unnest(@ids::uuid[]) AS x
ON CONFLICT DO NOTHING;

-- name: InsertRecipeCategories :exec
INSERT INTO recipe_categories (recipe_id, category_id, group_id)
SELECT @recipe_id, x, @group_id FROM unnest(@ids::uuid[]) AS x
ON CONFLICT DO NOTHING;

-- name: InsertRecipeTools :exec
INSERT INTO recipe_tools (recipe_id, tool_id, group_id)
SELECT @recipe_id, x, @group_id FROM unnest(@ids::uuid[]) AS x
ON CONFLICT DO NOTHING;

-- name: RecipeReaches :one
-- True when a chain of sub-recipe links leads from one of @starts to @target.
WITH RECURSIVE reach (id) AS (
    SELECT x FROM unnest(@starts::uuid[]) AS x
    UNION
    SELECT i.referenced_recipe_id
    FROM recipe_ingredients i JOIN reach ON i.recipe_id = reach.id
    WHERE i.referenced_recipe_id IS NOT NULL
)
SELECT EXISTS (SELECT 1 FROM reach WHERE reach.id = @target::uuid)::bool;

-- name: ListRecipesByIDs :many
SELECT * FROM recipes WHERE group_id = @group_id AND id = ANY(@ids::uuid[]);

-- name: ListHouseholdFoodIDs :many
-- The foods that the household has on hand.
SELECT food_id FROM household_foods WHERE household_id = $1 AND group_id = $2;

-- name: ListHouseholdToolIDs :many
-- The tools that the household has.
SELECT tool_id FROM household_tools WHERE household_id = $1 AND group_id = $2;

-- name: GetPublicRecipe :one
-- A recipe that people who are not signed in can read: it is public, and
-- its household is not private.
SELECT r.* FROM recipes r
JOIN households h ON h.id = r.household_id
WHERE r.id = @id AND r.is_public AND NOT h.private;

-- name: GetPublicRecipeBySlug :one
SELECT r.* FROM recipes r
JOIN households h ON h.id = r.household_id
WHERE r.slug = @slug AND r.group_id = @group_id AND r.is_public AND NOT h.private;

-- name: ListPublicRecipesByIDs :many
SELECT r.* FROM recipes r
JOIN households h ON h.id = r.household_id
WHERE r.group_id = @group_id AND r.id = ANY(@ids::uuid[]) AND r.is_public AND NOT h.private;

-- name: LockRecipesForUpdate :many
-- Serializes writers of many recipes. The order by id keeps two bulk
-- changes from waiting on each other.
SELECT * FROM recipes WHERE group_id = @group_id AND id = ANY(@ids::uuid[]) ORDER BY id FOR UPDATE;

-- name: SetRecipeSettings :one
-- Changes the settings that are not null, and marks the recipe as changed.
UPDATE recipes SET
    is_public = coalesce(sqlc.narg(is_public)::boolean, is_public),
    show_nutrition = coalesce(sqlc.narg(show_nutrition)::boolean, show_nutrition),
    show_assets = coalesce(sqlc.narg(show_assets)::boolean, show_assets),
    landscape_view = coalesce(sqlc.narg(landscape_view)::boolean, landscape_view),
    disable_comments = coalesce(sqlc.narg(disable_comments)::boolean, disable_comments),
    locked = coalesce(sqlc.narg(locked)::boolean, locked),
    updated_at = now()
WHERE id = @id AND group_id = @group_id
RETURNING *;

-- name: AddTagsToRecipes :exec
INSERT INTO recipe_tags (recipe_id, tag_id, group_id)
SELECT r, t, @group_id FROM unnest(@recipe_ids::uuid[]) AS r CROSS JOIN unnest(@tag_ids::uuid[]) AS t
ON CONFLICT DO NOTHING;

-- name: AddCategoriesToRecipes :exec
INSERT INTO recipe_categories (recipe_id, category_id, group_id)
SELECT r, c, @group_id FROM unnest(@recipe_ids::uuid[]) AS r CROSS JOIN unnest(@category_ids::uuid[]) AS c
ON CONFLICT DO NOTHING;
