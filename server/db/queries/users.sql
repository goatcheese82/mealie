-- name: CreateUser :one
INSERT INTO users (
    group_id, household_id, email, username, full_name, password_hash,
    is_admin, can_manage_group, can_manage_household, can_invite, can_organize
) VALUES (
    @group_id, @household_id, @email, @username, @full_name, @password_hash,
    @is_admin, @can_manage_group, @can_manage_household, @can_invite, @can_organize
)
RETURNING *;

-- name: GetUser :one
SELECT * FROM users WHERE id = $1;

-- name: GetUserByLogin :one
-- Matches an email or a username, without regard to case.
SELECT * FROM users WHERE email = @login::citext OR username = @login::citext LIMIT 1;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE email = $1;

-- name: ListHouseholdMembers :many
SELECT * FROM users WHERE household_id = $1 AND group_id = $2 ORDER BY full_name, username;

-- name: UpdateProfile :one
UPDATE users
SET full_name = @full_name, email = @email, username = @username, updated_at = now()
WHERE id = @id
RETURNING *;

-- name: SetPassword :exec
UPDATE users
SET password_hash = $2, failed_logins = 0, locked_at = NULL, updated_at = now()
WHERE id = $1;

-- name: SetMemberPermissions :one
UPDATE users
SET can_manage_household = @can_manage_household,
    can_invite = @can_invite,
    can_organize = @can_organize,
    updated_at = now()
WHERE id = @id AND household_id = @household_id AND group_id = @group_id
RETURNING *;

-- name: RecordFailedLogin :one
-- Counts a failed login and locks the account when it reaches max_attempts.
UPDATE users
SET failed_logins = failed_logins + 1,
    locked_at = CASE WHEN failed_logins + 1 >= @max_attempts::int THEN now() ELSE locked_at END
WHERE id = @id
RETURNING failed_logins, locked_at;

-- name: ResetFailedLogins :exec
UPDATE users SET failed_logins = 0, locked_at = NULL WHERE id = $1;

-- name: ListUsers :many
SELECT * FROM users ORDER BY group_id, household_id, username;
