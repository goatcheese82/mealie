-- name: ListRecipeShareLinks :many
-- The links of a recipe that have not ended, the oldest first.
SELECT sqlc.embed(l), coalesce(nullif(u.full_name, ''), u.username::text, '')::text AS user_name
FROM recipe_share_links l
LEFT JOIN users u ON u.id = l.user_id
WHERE l.recipe_id = @recipe_id AND l.group_id = @group_id AND l.expires_at > now()
ORDER BY l.created_at, l.id;

-- name: CountRecipeShareLinks :one
SELECT count(*) FROM recipe_share_links WHERE recipe_id = @recipe_id AND expires_at > now();

-- name: CreateRecipeShareLink :one
INSERT INTO recipe_share_links (group_id, recipe_id, token, user_id, expires_at)
VALUES (@group_id, @recipe_id, @token, @user_id, @expires_at)
RETURNING *;

-- name: DeleteRecipeShareLink :execrows
DELETE FROM recipe_share_links WHERE id = @id AND group_id = @group_id;

-- name: GetRecipeShareLinkByToken :one
SELECT * FROM recipe_share_links WHERE token = @token AND expires_at > now();

-- name: DeleteExpiredRecipeShareLinks :execrows
DELETE FROM recipe_share_links WHERE expires_at <= now();

-- name: GetPublicGroup :one
-- A group has public pages when one of its households is not private.
SELECT g.* FROM groups g
WHERE g.slug = @slug
  AND EXISTS (SELECT 1 FROM households h WHERE h.group_id = g.id AND NOT h.private);

-- name: ListPublicHouseholds :many
SELECT id, name, slug FROM households WHERE group_id = @group_id AND NOT private ORDER BY name, id;

-- name: ListPublicCookbooks :many
-- The public cookbooks of the households that are not private.
SELECT sqlc.embed(c), h.name AS household_name
FROM cookbooks c
JOIN households h ON h.id = c.household_id
WHERE c.group_id = @group_id AND c.is_public AND NOT h.private
ORDER BY h.name, c.position, c.id;

-- name: ListPublicTags :many
-- The tags that a public recipe has.
SELECT t.id, t.name, t.slug FROM tags t
WHERE t.group_id = @group_id AND EXISTS (
    SELECT 1 FROM recipe_tags x
    JOIN recipes r ON r.id = x.recipe_id
    JOIN households h ON h.id = r.household_id
    WHERE x.tag_id = t.id AND r.is_public AND NOT h.private)
ORDER BY t.name, t.id;

-- name: ListPublicCategories :many
SELECT t.id, t.name, t.slug FROM categories t
WHERE t.group_id = @group_id AND EXISTS (
    SELECT 1 FROM recipe_categories x
    JOIN recipes r ON r.id = x.recipe_id
    JOIN households h ON h.id = r.household_id
    WHERE x.category_id = t.id AND r.is_public AND NOT h.private)
ORDER BY t.name, t.id;

-- name: ListPublicTools :many
SELECT t.id, t.name, t.slug FROM tools t
WHERE t.group_id = @group_id AND EXISTS (
    SELECT 1 FROM recipe_tools x
    JOIN recipes r ON r.id = x.recipe_id
    JOIN households h ON h.id = r.household_id
    WHERE x.tool_id = t.id AND r.is_public AND NOT h.private)
ORDER BY t.name, t.id;

-- name: ListPublicFoods :many
-- The foods that an ingredient line of a public recipe has.
SELECT f.id, f.name, f.plural_name FROM foods f
WHERE f.group_id = @group_id AND EXISTS (
    SELECT 1 FROM recipe_ingredients i
    JOIN recipes r ON r.id = i.recipe_id
    JOIN households h ON h.id = r.household_id
    WHERE i.food_id = f.id AND r.is_public AND NOT h.private)
ORDER BY f.name, f.id;
