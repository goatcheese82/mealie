-- The queries of the instance admin. They see every group.

-- name: LockAdmin :exec
-- Serializes the changes of users, groups and households by an admin, so
-- that the checks before a change (the last admin, a group without
-- people) still hold when it is written.
SELECT pg_advisory_xact_lock(hashtext('mealie-admin'));

-- name: AdminListUsers :many
SELECT sqlc.embed(u), g.name AS group_name, h.name AS household_name
FROM users u
JOIN groups g ON g.id = u.group_id
JOIN households h ON h.id = u.household_id
ORDER BY lower(g.name), lower(h.name), lower(u.username::text);

-- name: AdminGetUser :one
SELECT sqlc.embed(u), g.name AS group_name, h.name AS household_name
FROM users u
JOIN groups g ON g.id = u.group_id
JOIN households h ON h.id = u.household_id
WHERE u.id = @id;

-- name: AdminCreateUser :one
INSERT INTO users (
    group_id, household_id, email, username, full_name, password_hash,
    is_admin, can_manage_group, can_manage_household, can_invite, can_organize
) VALUES (
    @group_id, @household_id, @email, @username, @full_name, @password_hash,
    @is_admin, @can_manage_group, @can_manage_household, @can_invite, @can_organize
)
RETURNING id;

-- name: AdminUpdateUser :exec
UPDATE users
SET group_id = @group_id, household_id = @household_id,
    email = @email, username = @username, full_name = @full_name,
    is_admin = @is_admin, can_manage_group = @can_manage_group,
    can_manage_household = @can_manage_household, can_invite = @can_invite,
    can_organize = @can_organize, updated_at = now()
WHERE id = @id;

-- name: AdminDeleteUser :execrows
DELETE FROM users WHERE id = @id;

-- name: CountAdmins :one
SELECT count(*) FROM users WHERE is_admin;

-- name: AdminListGroups :many
SELECT sqlc.embed(g),
    (SELECT count(*) FROM households h WHERE h.group_id = g.id) AS households,
    (SELECT count(*) FROM users u WHERE u.group_id = g.id) AS users,
    (SELECT count(*) FROM recipes r WHERE r.group_id = g.id) AS recipes
FROM groups g
ORDER BY lower(g.name);

-- name: AdminGetGroup :one
SELECT sqlc.embed(g),
    (SELECT count(*) FROM households h WHERE h.group_id = g.id) AS households,
    (SELECT count(*) FROM users u WHERE u.group_id = g.id) AS users,
    (SELECT count(*) FROM recipes r WHERE r.group_id = g.id) AS recipes
FROM groups g
WHERE g.id = @id;

-- name: RenameGroup :execrows
-- The slug stays: it is in the addresses of the public pages.
UPDATE groups SET name = @name, updated_at = now() WHERE id = @id;

-- name: DeleteGroup :execrows
DELETE FROM groups WHERE id = @id;

-- name: AdminListHouseholds :many
SELECT sqlc.embed(h), g.name AS group_name,
    (SELECT count(*) FROM users u WHERE u.household_id = h.id) AS users,
    (SELECT count(*) FROM recipes r WHERE r.household_id = h.id) AS recipes
FROM households h
JOIN groups g ON g.id = h.group_id
ORDER BY lower(g.name), lower(h.name);

-- name: AdminGetHousehold :one
SELECT sqlc.embed(h), g.name AS group_name,
    (SELECT count(*) FROM users u WHERE u.household_id = h.id) AS users,
    (SELECT count(*) FROM recipes r WHERE r.household_id = h.id) AS recipes
FROM households h
JOIN groups g ON g.id = h.group_id
WHERE h.id = @id;

-- name: AdminUpdateHousehold :execrows
UPDATE households
SET name = @name, private = @private, first_day_of_week = @first_day_of_week,
    lock_recipe_edits = @lock_recipe_edits, updated_at = now()
WHERE id = @id;

-- name: DeleteHousehold :execrows
DELETE FROM households WHERE id = @id;

-- name: ListRecipeIDsOfGroup :many
SELECT id FROM recipes WHERE group_id = @group_id;

-- name: ListRecipeIDsOfHousehold :many
SELECT id FROM recipes WHERE household_id = @household_id;

-- name: ListAllRecipeIDs :many
SELECT id FROM recipes;

-- name: AdminStatistics :one
SELECT
    (SELECT count(*) FROM recipes) AS recipes,
    (SELECT count(*) FROM users) AS users,
    (SELECT count(*) FROM groups) AS groups,
    (SELECT count(*) FROM households) AS households,
    (SELECT count(*) FROM categories) AS categories,
    (SELECT count(*) FROM tags) AS tags,
    (SELECT count(*) FROM tools) AS tools,
    (SELECT count(*) FROM foods) AS foods,
    (SELECT count(*) FROM units) AS units,
    (SELECT count(*) FROM cookbooks) AS cookbooks,
    (SELECT count(*) FROM meal_plan_entries) AS meal_plan_entries,
    (SELECT count(*) FROM shopping_lists) AS shopping_lists,
    (SELECT count(*) FROM recipe_comments) AS comments;

-- name: DatabaseInfo :one
SELECT current_setting('server_version')::text AS version,
    pg_database_size(current_database())::bigint AS size;
