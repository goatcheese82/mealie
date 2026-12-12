-- name: CountUsers :one
SELECT count(*) FROM users;

-- name: CreateGroup :one
INSERT INTO groups (name, slug) VALUES ($1, $2)
RETURNING *;

-- name: GetGroup :one
SELECT * FROM groups WHERE id = $1;

-- name: CreateHousehold :one
INSERT INTO households (group_id, name, slug) VALUES ($1, $2, $3)
RETURNING *;

-- name: GetHousehold :one
SELECT * FROM households WHERE id = $1 AND group_id = $2;

-- name: ListHouseholds :many
SELECT * FROM households WHERE group_id = $1 ORDER BY name;

-- name: UpdateHousehold :one
UPDATE households
SET name = @name, private = @private, first_day_of_week = @first_day_of_week,
    lock_recipe_edits = @lock_recipe_edits, updated_at = now()
WHERE id = @id AND group_id = @group_id
RETURNING *;

-- name: LockSetup :exec
-- Serializes first-run setup within a transaction.
SELECT pg_advisory_xact_lock(hashtext('mealie-setup'));
