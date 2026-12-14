-- name: ListShoppingLists :many
-- The lists of a household, the newest first, with how many items each
-- one has and how many of them are not checked.
SELECT sqlc.embed(l),
       (SELECT count(*) FROM shopping_list_items i WHERE i.list_id = l.id)::int AS item_count,
       (SELECT count(*) FROM shopping_list_items i WHERE i.list_id = l.id AND NOT i.checked)::int AS open_count
FROM shopping_lists l
WHERE l.household_id = @household_id
ORDER BY l.created_at DESC, l.id DESC;

-- name: CountShoppingLists :one
SELECT count(*) FROM shopping_lists WHERE household_id = @household_id;

-- name: GetShoppingList :one
SELECT * FROM shopping_lists WHERE id = @id AND household_id = @household_id;

-- name: LockShoppingList :one
-- One change at a time for a list, so two requests cannot merge into the
-- same item or give the same position.
SELECT * FROM shopping_lists WHERE id = @id AND household_id = @household_id FOR UPDATE;

-- name: CreateShoppingList :one
INSERT INTO shopping_lists (group_id, household_id, user_id, name)
VALUES (@group_id, @household_id, @user_id, @name)
RETURNING *;

-- name: RenameShoppingList :one
UPDATE shopping_lists SET name = @name, updated_at = now()
WHERE id = @id AND household_id = @household_id
RETURNING *;

-- name: TouchShoppingList :one
-- The time of the clock and not of the transaction: of two changes, the one
-- that had the list last has the later time, so a client can tell which
-- answer is the newest.
UPDATE shopping_lists SET updated_at = clock_timestamp() WHERE id = @id RETURNING *;

-- name: DeleteShoppingList :execrows
DELETE FROM shopping_lists WHERE id = @id AND household_id = @household_id;

-- name: ListShoppingListItems :many
SELECT i.id, i.position, i.checked, i.quantity, i.unit_id, i.food_id, i.label_id, i.note,
       i.created_at, i.updated_at,
       u.name AS unit_name, u.plural_name AS unit_plural_name, u.abbreviation AS unit_abbreviation,
       u.plural_abbreviation AS unit_plural_abbreviation, u.use_abbreviation AS unit_use_abbreviation,
       u.fraction AS unit_fraction,
       f.name AS food_name, f.plural_name AS food_plural_name, f.label_id AS food_label_id
FROM shopping_list_items i
LEFT JOIN units u ON u.id = i.unit_id
LEFT JOIN foods f ON f.id = i.food_id
WHERE i.list_id = @list_id
ORDER BY i.position, i.id;

-- name: ListShoppingListItemRecipes :many
SELECT r.item_id, r.recipe_id, r.quantity, r.scale, r.note
FROM shopping_list_item_recipes r
JOIN shopping_list_items i ON i.id = r.item_id
WHERE i.list_id = @list_id
ORDER BY r.item_id, r.recipe_id;

-- name: UpsertShoppingListItems :exec
-- Writes new items and items that changed. The rows are JSON because
-- sqlc does not accept unnest() with more than one array.
INSERT INTO shopping_list_items (id, list_id, group_id, position, checked, quantity, unit_id, food_id, label_id, note)
SELECT o.id, @list_id, @group_id, o.position, o.checked, o.quantity, o.unit_id, o.food_id, o.label_id, o.note
FROM jsonb_to_recordset(@rows::jsonb)
    AS o(id uuid, position integer, checked boolean, quantity double precision,
         unit_id uuid, food_id uuid, label_id uuid, note text)
ON CONFLICT (id) DO UPDATE
SET position = EXCLUDED.position, checked = EXCLUDED.checked, quantity = EXCLUDED.quantity,
    unit_id = EXCLUDED.unit_id, food_id = EXCLUDED.food_id, label_id = EXCLUDED.label_id,
    note = EXCLUDED.note, updated_at = now()
WHERE shopping_list_items.list_id = EXCLUDED.list_id;

-- name: DeleteShoppingListItems :exec
DELETE FROM shopping_list_items WHERE list_id = @list_id AND id = ANY(@ids::uuid[]);

-- name: DeleteShoppingListItemRecipes :exec
DELETE FROM shopping_list_item_recipes r
USING shopping_list_items i
WHERE i.id = r.item_id AND i.list_id = @list_id AND r.item_id = ANY(@item_ids::uuid[]);

-- name: InsertShoppingListItemRecipes :exec
INSERT INTO shopping_list_item_recipes (item_id, recipe_id, group_id, quantity, scale, note)
SELECT o.item_id, o.recipe_id, @group_id, o.quantity, o.scale, o.note
FROM jsonb_to_recordset(@rows::jsonb)
    AS o(item_id uuid, recipe_id uuid, quantity double precision, scale double precision, note text);

-- name: ListShoppingListLabels :many
-- All labels of the group in the order of the list. The labels that the
-- list has no place for come last, by name.
SELECT l.id, l.name, l.color
FROM labels l
LEFT JOIN shopping_list_labels o ON o.label_id = l.id AND o.list_id = @list_id
WHERE l.group_id = @group_id
ORDER BY o.position NULLS LAST, lower(l.name), l.id;

-- name: DeleteShoppingListLabels :exec
DELETE FROM shopping_list_labels WHERE list_id = @list_id;

-- name: InsertShoppingListLabels :execrows
INSERT INTO shopping_list_labels (list_id, label_id, group_id, position)
SELECT @list_id, l.id, l.group_id, (o.ord - 1)::int
FROM unnest(@label_ids::uuid[]) WITH ORDINALITY AS o(id, ord)
JOIN labels l ON l.id = o.id AND l.group_id = @group_id;

-- name: ListUnitMeasures :many
-- The units of a group that convert to other units.
SELECT id, standard_quantity, standard_unit FROM units
WHERE group_id = @group_id AND standard_quantity IS NOT NULL AND standard_unit IS NOT NULL;

-- name: ListIngredientsForShopping :many
-- The lines of recipes, for the items that a recipe puts on a list.
SELECT id, recipe_id, quantity, unit_id, food_id, note, original_text, referenced_recipe_id
FROM recipe_ingredients
WHERE group_id = @group_id AND recipe_id = ANY(@recipe_ids::uuid[])
ORDER BY recipe_id, position;

-- name: MergeFoodShoppingItems :exec
UPDATE shopping_list_items SET food_id = @into_id
WHERE food_id = @from_id AND group_id = @group_id;

-- name: MergeUnitShoppingItems :exec
UPDATE shopping_list_items SET unit_id = @into_id
WHERE unit_id = @from_id AND group_id = @group_id;

-- name: ListRecipeLinesForShopping :many
-- The lines of recipes as a person reads them, before they go on a list.
SELECT i.id, i.recipe_id, i.quantity, i.unit_id, i.food_id, i.note, i.original_text, i.referenced_recipe_id,
       u.name AS unit_name, u.plural_name AS unit_plural_name, u.abbreviation AS unit_abbreviation,
       u.plural_abbreviation AS unit_plural_abbreviation, u.use_abbreviation AS unit_use_abbreviation,
       u.fraction AS unit_fraction,
       f.name AS food_name, f.plural_name AS food_plural_name,
       r.name AS referenced_recipe_name, r.slug AS referenced_recipe_slug,
       (h.food_id IS NOT NULL)::boolean AS on_hand
FROM recipe_ingredients i
LEFT JOIN units u ON u.id = i.unit_id
LEFT JOIN foods f ON f.id = i.food_id
LEFT JOIN recipes r ON r.id = i.referenced_recipe_id
LEFT JOIN household_foods h ON h.food_id = i.food_id AND h.household_id = @household_id
WHERE i.group_id = @group_id AND i.recipe_id = ANY(@recipe_ids::uuid[])
ORDER BY i.recipe_id, i.position;
