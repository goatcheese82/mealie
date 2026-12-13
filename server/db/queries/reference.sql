-- name: ListTags :many
-- Keyset page ordered by search rank, then name. Pass after_rank -1 for the first page.
SELECT x.id, x.group_id, x.name, x.slug, x.created_at, x.updated_at,
       x.rank::int AS rank, search_norm(x.name) AS sort_name,
       (SELECT count(*) FROM recipe_tags l WHERE l.tag_id = x.id) AS recipe_count
FROM (
    SELECT t.*, search_rank(t.name, @q::text) AS rank
    FROM tags t
    WHERE t.group_id = @group_id
      AND (@q::text = '' OR search_norm(t.name) LIKE '%' || search_norm(@pattern::text) || '%')
) x
WHERE (x.rank, search_norm(x.name), x.id) > (@after_rank::int, @after_name::text, @after_id::uuid)
ORDER BY x.rank, search_norm(x.name), x.id
LIMIT @lim;

-- name: GetTag :one
SELECT * FROM tags WHERE id = $1 AND group_id = $2;

-- name: CreateTag :one
INSERT INTO tags (group_id, name, slug) VALUES ($1, $2, $3)
RETURNING *;

-- name: UpdateTag :one
UPDATE tags SET name = $3, slug = $4, updated_at = now()
WHERE id = $1 AND group_id = $2
RETURNING *;

-- name: DeleteTag :execrows
DELETE FROM tags WHERE id = $1 AND group_id = $2;

-- name: ListCategories :many
-- Keyset page ordered by search rank, then name. Pass after_rank -1 for the first page.
SELECT x.id, x.group_id, x.name, x.slug, x.created_at, x.updated_at,
       x.rank::int AS rank, search_norm(x.name) AS sort_name,
       (SELECT count(*) FROM recipe_categories l WHERE l.category_id = x.id) AS recipe_count
FROM (
    SELECT t.*, search_rank(t.name, @q::text) AS rank
    FROM categories t
    WHERE t.group_id = @group_id
      AND (@q::text = '' OR search_norm(t.name) LIKE '%' || search_norm(@pattern::text) || '%')
) x
WHERE (x.rank, search_norm(x.name), x.id) > (@after_rank::int, @after_name::text, @after_id::uuid)
ORDER BY x.rank, search_norm(x.name), x.id
LIMIT @lim;

-- name: GetCategory :one
SELECT * FROM categories WHERE id = $1 AND group_id = $2;

-- name: CreateCategory :one
INSERT INTO categories (group_id, name, slug) VALUES ($1, $2, $3)
RETURNING *;

-- name: UpdateCategory :one
UPDATE categories SET name = $3, slug = $4, updated_at = now()
WHERE id = $1 AND group_id = $2
RETURNING *;

-- name: DeleteCategory :execrows
DELETE FROM categories WHERE id = $1 AND group_id = $2;

-- name: ListTools :many
SELECT x.id, x.group_id, x.name, x.slug, x.created_at, x.updated_at,
       x.on_hand::bool AS on_hand, x.rank::int AS rank, search_norm(x.name) AS sort_name,
       (SELECT count(*) FROM recipe_tools l WHERE l.tool_id = x.id) AS recipe_count
FROM (
    SELECT t.*, search_rank(t.name, @q::text) AS rank,
           EXISTS (SELECT 1 FROM household_tools ht
                   WHERE ht.tool_id = t.id AND ht.household_id = @household_id) AS on_hand
    FROM tools t
    WHERE t.group_id = @group_id
      AND (@q::text = '' OR search_norm(t.name) LIKE '%' || search_norm(@pattern::text) || '%')
) x
WHERE (x.rank, search_norm(x.name), x.id) > (@after_rank::int, @after_name::text, @after_id::uuid)
ORDER BY x.rank, search_norm(x.name), x.id
LIMIT @lim;

-- name: GetTool :one
SELECT sqlc.embed(t),
       EXISTS (SELECT 1 FROM household_tools ht
               WHERE ht.tool_id = t.id AND ht.household_id = @household_id)::bool AS on_hand
FROM tools t
WHERE t.id = @id AND t.group_id = @group_id;

-- name: CreateTool :one
INSERT INTO tools (group_id, name, slug) VALUES ($1, $2, $3)
RETURNING *;

-- name: UpdateTool :one
UPDATE tools SET name = $3, slug = $4, updated_at = now()
WHERE id = $1 AND group_id = $2
RETURNING *;

-- name: DeleteTool :execrows
DELETE FROM tools WHERE id = $1 AND group_id = $2;

-- name: SetToolOnHand :exec
INSERT INTO household_tools (household_id, tool_id, group_id) VALUES ($1, $2, $3)
ON CONFLICT DO NOTHING;

-- name: UnsetToolOnHand :exec
DELETE FROM household_tools WHERE household_id = $1 AND tool_id = $2;

-- name: ListLabels :many
SELECT x.id, x.group_id, x.name, x.color, x.created_at, x.updated_at,
       x.rank::int AS rank, search_norm(x.name) AS sort_name
FROM (
    SELECT l.*, search_rank(l.name, @q::text) AS rank
    FROM labels l
    WHERE l.group_id = @group_id
      AND (@q::text = '' OR search_norm(l.name) LIKE '%' || search_norm(@pattern::text) || '%')
) x
WHERE (x.rank, search_norm(x.name), x.id) > (@after_rank::int, @after_name::text, @after_id::uuid)
ORDER BY x.rank, search_norm(x.name), x.id
LIMIT @lim;

-- name: GetLabel :one
SELECT * FROM labels WHERE id = $1 AND group_id = $2;

-- name: CreateLabel :one
INSERT INTO labels (group_id, name, color) VALUES ($1, $2, $3)
RETURNING *;

-- name: UpdateLabel :one
UPDATE labels SET name = $3, color = $4, updated_at = now()
WHERE id = $1 AND group_id = $2
RETURNING *;

-- name: DeleteLabel :execrows
DELETE FROM labels WHERE id = $1 AND group_id = $2;

-- name: SeedLabels :execrows
INSERT INTO labels (group_id, name)
SELECT @group_id, n FROM unnest(@names::text[]) AS n
ON CONFLICT (group_id, name) DO NOTHING;

-- name: ListUnits :many
SELECT x.id, x.group_id, x.name, x.plural_name, x.description, x.abbreviation, x.plural_abbreviation,
       x.use_abbreviation, x.fraction, x.aliases, x.standard_quantity, x.standard_unit,
       x.created_at, x.updated_at, x.rank::int AS rank, search_norm(x.name) AS sort_name
FROM (
    SELECT u.*, search_rank(u.name, @q::text) AS rank
    FROM units u
    WHERE u.group_id = @group_id
      AND (@q::text = ''
           OR search_norm(u.name) LIKE '%' || search_norm(@pattern::text) || '%'
           OR search_norm(u.plural_name) LIKE '%' || search_norm(@pattern::text) || '%'
           OR search_norm(u.abbreviation) = search_norm(@q::text)
           OR search_norm(u.plural_abbreviation) = search_norm(@q::text)
           OR EXISTS (SELECT 1 FROM unnest(u.aliases) a
                      WHERE search_norm(a) LIKE '%' || search_norm(@pattern::text) || '%'))
) x
WHERE (x.rank, search_norm(x.name), x.id) > (@after_rank::int, @after_name::text, @after_id::uuid)
ORDER BY x.rank, search_norm(x.name), x.id
LIMIT @lim;

-- name: GetUnit :one
SELECT * FROM units WHERE id = $1 AND group_id = $2;

-- name: CreateUnit :one
INSERT INTO units (group_id, name, plural_name, description, abbreviation, plural_abbreviation,
                   use_abbreviation, fraction, aliases, standard_quantity, standard_unit)
VALUES (@group_id, @name, @plural_name, @description, @abbreviation, @plural_abbreviation,
        @use_abbreviation, @fraction, @aliases, @standard_quantity, @standard_unit)
RETURNING *;

-- name: UpdateUnit :one
UPDATE units
SET name = @name, plural_name = @plural_name, description = @description,
    abbreviation = @abbreviation, plural_abbreviation = @plural_abbreviation,
    use_abbreviation = @use_abbreviation, fraction = @fraction, aliases = @aliases,
    standard_quantity = @standard_quantity, standard_unit = @standard_unit, updated_at = now()
WHERE id = @id AND group_id = @group_id
RETURNING *;

-- name: DeleteUnit :execrows
DELETE FROM units WHERE id = $1 AND group_id = $2;

-- name: SeedUnits :execrows
-- rows is a JSON array of objects. A standard_quantity of 0 means none.
INSERT INTO units (group_id, name, plural_name, description, abbreviation, plural_abbreviation,
                   standard_quantity, standard_unit)
SELECT @group_id, s.name, s.plural_name, s.description, s.abbreviation, s.plural_abbreviation,
       NULLIF(s.standard_quantity, 0), NULLIF(s.standard_unit, '')
FROM jsonb_to_recordset(@rows::jsonb)
     AS s(name text, plural_name text, description text, abbreviation text, plural_abbreviation text,
          standard_quantity float8, standard_unit text)
ON CONFLICT (group_id, name) DO NOTHING;

-- name: ListFoods :many
SELECT x.id, x.group_id, x.name, x.plural_name, x.description, x.label_id, x.aliases, x.extras,
       x.created_at, x.updated_at, x.on_hand::bool AS on_hand,
       x.rank::int AS rank, search_norm(x.name) AS sort_name
FROM (
    SELECT f.*, search_rank(f.name, @q::text) AS rank,
           EXISTS (SELECT 1 FROM household_foods hf
                   WHERE hf.food_id = f.id AND hf.household_id = @household_id) AS on_hand
    FROM foods f
    WHERE f.group_id = @group_id
      AND (sqlc.narg(label_id)::uuid IS NULL OR f.label_id = sqlc.narg(label_id)::uuid)
      AND (@q::text = ''
           OR search_norm(f.name) LIKE '%' || search_norm(@pattern::text) || '%'
           OR search_norm(f.plural_name) LIKE '%' || search_norm(@pattern::text) || '%'
           OR EXISTS (SELECT 1 FROM unnest(f.aliases) a
                      WHERE search_norm(a) LIKE '%' || search_norm(@pattern::text) || '%'))
) x
WHERE (x.rank, search_norm(x.name), x.id) > (@after_rank::int, @after_name::text, @after_id::uuid)
ORDER BY x.rank, search_norm(x.name), x.id
LIMIT @lim;

-- name: GetFood :one
SELECT sqlc.embed(f),
       EXISTS (SELECT 1 FROM household_foods hf
               WHERE hf.food_id = f.id AND hf.household_id = @household_id)::bool AS on_hand
FROM foods f
WHERE f.id = @id AND f.group_id = @group_id;

-- name: CreateFood :one
INSERT INTO foods (group_id, name, plural_name, description, label_id, aliases, extras)
VALUES (@group_id, @name, @plural_name, @description, @label_id, @aliases, @extras)
RETURNING *;

-- name: UpdateFood :one
UPDATE foods
SET name = @name, plural_name = @plural_name, description = @description, label_id = @label_id,
    aliases = @aliases, extras = @extras, updated_at = now()
WHERE id = @id AND group_id = @group_id
RETURNING *;

-- name: DeleteFood :execrows
DELETE FROM foods WHERE id = $1 AND group_id = $2;

-- name: SetFoodOnHand :exec
INSERT INTO household_foods (household_id, food_id, group_id) VALUES ($1, $2, $3)
ON CONFLICT DO NOTHING;

-- name: UnsetFoodOnHand :exec
DELETE FROM household_foods WHERE household_id = $1 AND food_id = $2;

-- name: SeedFoods :execrows
-- rows is a JSON array of {name, plural_name, label_name}.
INSERT INTO foods (group_id, name, plural_name, label_id)
SELECT @group_id, s.name, s.plural_name, l.id
FROM jsonb_to_recordset(@rows::jsonb) AS s(name text, plural_name text, label_name text)
LEFT JOIN labels l ON l.group_id = @group_id AND l.name = s.label_name
ON CONFLICT (group_id, name) DO NOTHING;
