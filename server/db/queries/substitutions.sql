-- name: ListFoodSubstitutions :many
-- The substitutions of several foods, with the name of each substitute.
SELECT s.food_id, s.note, s.substitute_food_id, f.name AS substitute_name, f.plural_name AS substitute_plural_name
FROM food_substitutions s
LEFT JOIN foods f ON f.id = s.substitute_food_id
WHERE s.food_id = ANY(@food_ids::uuid[])
ORDER BY s.food_id, s.position, s.id;

-- name: DeleteFoodSubstitutions :exec
DELETE FROM food_substitutions WHERE food_id = @food_id AND group_id = @group_id;

-- name: InsertFoodSubstitutions :exec
INSERT INTO food_substitutions (food_id, group_id, substitute_food_id, note, position)
SELECT @food_id, @group_id, s.substitute_food_id, s.note, s.position
FROM jsonb_to_recordset(@rows::jsonb) AS s(substitute_food_id uuid, note text, position int);

-- name: ListRecipeIngredientSubstitutions :many
SELECT s.ingredient_id, s.note, s.substitute_food_id, f.name AS substitute_name, f.plural_name AS substitute_plural_name
FROM recipe_ingredient_substitutions s
JOIN recipe_ingredients i ON i.id = s.ingredient_id
LEFT JOIN foods f ON f.id = s.substitute_food_id
WHERE i.recipe_id = $1
ORDER BY s.ingredient_id, s.position, s.id;

-- name: InsertRecipeIngredientSubstitutions :exec
INSERT INTO recipe_ingredient_substitutions (ingredient_id, group_id, substitute_food_id, note, position)
SELECT s.ingredient_id, @group_id, s.substitute_food_id, s.note, s.position
FROM jsonb_to_recordset(@rows::jsonb) AS s(ingredient_id uuid, substitute_food_id uuid, note text, position int);

-- name: MergeFoodIngredients :exec
UPDATE recipe_ingredients SET food_id = @into_id
WHERE food_id = @from_id AND group_id = @group_id;

-- name: MergeFoodOnHand :exec
INSERT INTO household_foods (household_id, food_id, group_id)
SELECT hf.household_id, @into_id, hf.group_id
FROM household_foods hf
WHERE hf.food_id = @from_id AND hf.group_id = @group_id
ON CONFLICT DO NOTHING;

-- name: MergeFoodSubstitutionsOut :exec
-- Moves "from can be replaced by X" to the target. It leaves the rows
-- that would say "the target replaces itself" or repeat a row of the
-- target. Those go when the merged food is deleted.
UPDATE food_substitutions s
SET food_id = @into_id,
    position = s.position + (SELECT COALESCE(max(e.position) + 1, 0) FROM food_substitutions e WHERE e.food_id = @into_id)
WHERE s.food_id = @from_id AND s.group_id = @group_id
  AND (s.substitute_food_id IS NULL
       OR (s.substitute_food_id <> @into_id
           AND NOT EXISTS (SELECT 1 FROM food_substitutions e
                           WHERE e.food_id = @into_id AND e.substitute_food_id = s.substitute_food_id)));

-- name: MergeFoodSubstitutionsIn :exec
-- Points "X can be replaced by from" at the target, with the same exceptions.
UPDATE food_substitutions s
SET substitute_food_id = @into_id
WHERE s.substitute_food_id = @from_id AND s.group_id = @group_id
  AND s.food_id <> @into_id
  AND NOT EXISTS (SELECT 1 FROM food_substitutions e
                  WHERE e.food_id = s.food_id AND e.substitute_food_id = @into_id);

-- name: MergeFoodRecipeSubstitutions :exec
-- Points the substitutions of recipe lines at the target. It leaves a row
-- when the line already uses the target, or already names it as a substitute.
UPDATE recipe_ingredient_substitutions s
SET substitute_food_id = @into_id
WHERE s.substitute_food_id = @from_id AND s.group_id = @group_id
  AND NOT EXISTS (SELECT 1 FROM recipe_ingredients i
                  WHERE i.id = s.ingredient_id AND i.food_id IN (@into_id, @from_id))
  AND NOT EXISTS (SELECT 1 FROM recipe_ingredient_substitutions e
                  WHERE e.ingredient_id = s.ingredient_id AND e.substitute_food_id = @into_id);

-- name: SetFoodAliases :exec
UPDATE foods SET aliases = @aliases, updated_at = now() WHERE id = @id AND group_id = @group_id;

-- name: MergeUnitIngredients :exec
UPDATE recipe_ingredients SET unit_id = @into_id
WHERE unit_id = @from_id AND group_id = @group_id;

-- name: SetUnitAliases :exec
UPDATE units SET aliases = @aliases, updated_at = now() WHERE id = @id AND group_id = @group_id;

-- name: CountTagRecipes :one
SELECT count(*) FROM recipe_tags WHERE tag_id = $1;

-- name: CountCategoryRecipes :one
SELECT count(*) FROM recipe_categories WHERE category_id = $1;

-- name: CountToolRecipes :one
SELECT count(*) FROM recipe_tools WHERE tool_id = $1;

-- name: DeleteSelfRecipeSubstitutions :exec
-- After a merge, a line can name its own food as a substitute. Those rows go.
DELETE FROM recipe_ingredient_substitutions s
USING recipe_ingredients i
WHERE i.id = s.ingredient_id AND i.food_id = s.substitute_food_id AND s.group_id = @group_id;
