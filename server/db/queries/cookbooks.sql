-- name: LockCookbooks :exec
-- One change at a time for the cookbooks of a household, so two requests
-- cannot give the same position.
SELECT pg_advisory_xact_lock(hashtextextended('cookbooks:' || sqlc.arg(household_id)::uuid::text, 0));

-- name: ListCookbooks :many
-- The cookbooks of the group. The ones of the household are first, then
-- the other households by name.
SELECT sqlc.embed(c), h.name AS household_name
FROM cookbooks c
JOIN households h ON h.id = c.household_id
WHERE c.group_id = @group_id
ORDER BY (c.household_id <> @household_id), h.name, c.position, c.id;

-- name: GetCookbook :one
SELECT sqlc.embed(c), h.name AS household_name
FROM cookbooks c
JOIN households h ON h.id = c.household_id
WHERE c.id = @id AND c.group_id = @group_id;

-- name: GetCookbookBySlug :one
SELECT sqlc.embed(c), h.name AS household_name
FROM cookbooks c
JOIN households h ON h.id = c.household_id
WHERE c.slug = @slug AND c.group_id = @group_id;

-- name: CountCookbooks :one
SELECT count(*) FROM cookbooks WHERE household_id = @household_id;

-- name: ListCookbookSlugs :many
-- The slugs in the group that are @slug or @slug with a number suffix.
SELECT slug FROM cookbooks
WHERE group_id = @group_id AND id <> @except_id
  AND (slug = @slug::text OR slug LIKE @slug::text || '-%');

-- name: CreateCookbook :one
-- The new cookbook goes after the other cookbooks of the household.
INSERT INTO cookbooks (group_id, household_id, name, slug, description, is_public, filter, position)
VALUES (@group_id, @household_id, @name, @slug, @description, @is_public, @filter,
        (SELECT coalesce(max(position) + 1, 0) FROM cookbooks WHERE household_id = @household_id))
RETURNING id;

-- name: UpdateCookbook :execrows
UPDATE cookbooks
SET name = @name, slug = @slug, description = @description, is_public = @is_public, filter = @filter,
    updated_at = now()
WHERE id = @id AND household_id = @household_id;

-- name: DeleteCookbook :execrows
DELETE FROM cookbooks WHERE id = @id AND household_id = @household_id;

-- name: ListCookbookIDs :many
-- The cookbooks of a household in their order.
SELECT id FROM cookbooks WHERE household_id = @household_id ORDER BY position, id;

-- name: PlaceCookbooks :exec
UPDATE cookbooks c
SET position = o.position
FROM jsonb_to_recordset(@rows::jsonb) AS o(id uuid, position int)
WHERE c.id = o.id AND c.household_id = @household_id;
