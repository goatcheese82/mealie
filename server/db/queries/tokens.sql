-- name: CreateSession :one
INSERT INTO sessions (user_id, token_hash, expires_at, user_agent)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetSessionUser :one
-- Returns the user behind a live session.
SELECT sqlc.embed(users), sessions.id AS session_id, sessions.expires_at AS session_expires_at
FROM sessions
JOIN users ON users.id = sessions.user_id
WHERE sessions.token_hash = $1 AND sessions.expires_at > now();

-- name: TouchSession :exec
UPDATE sessions SET last_seen_at = now(), expires_at = $2 WHERE id = $1;

-- name: DeleteSession :exec
DELETE FROM sessions WHERE token_hash = $1;

-- name: DeleteUserSessions :exec
DELETE FROM sessions WHERE user_id = $1;

-- name: DeleteUserSessionsExcept :exec
DELETE FROM sessions WHERE user_id = $1 AND id <> $2;

-- name: DeleteExpiredSessions :execrows
DELETE FROM sessions WHERE expires_at <= now();

-- name: CreateAPIToken :one
INSERT INTO api_tokens (user_id, name, token_hash) VALUES ($1, $2, $3)
RETURNING id, user_id, name, last_used_at, created_at;

-- name: ListAPITokens :many
SELECT id, user_id, name, last_used_at, created_at FROM api_tokens
WHERE user_id = $1 ORDER BY created_at DESC;

-- name: DeleteAPIToken :execrows
DELETE FROM api_tokens WHERE id = $1 AND user_id = $2;

-- name: GetAPITokenUser :one
SELECT sqlc.embed(users), api_tokens.id AS token_id
FROM api_tokens
JOIN users ON users.id = api_tokens.user_id
WHERE api_tokens.token_hash = $1;

-- name: TouchAPIToken :exec
UPDATE api_tokens SET last_used_at = now() WHERE id = $1;

-- name: CreateInvite :one
INSERT INTO invites (group_id, household_id, token_hash, uses_left, email, created_by, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id, group_id, household_id, uses_left, email, created_by, expires_at, created_at;

-- name: ListInvites :many
SELECT id, group_id, household_id, uses_left, email, created_by, expires_at, created_at
FROM invites
WHERE household_id = $1 AND group_id = $2 AND uses_left > 0 AND expires_at > now()
ORDER BY created_at DESC;

-- name: DeleteInvite :execrows
DELETE FROM invites WHERE id = $1 AND household_id = $2 AND group_id = $3;

-- name: UseInvite :one
-- Takes one use from a live invite. No row means the invite is used up, expired or unknown.
UPDATE invites SET uses_left = uses_left - 1
WHERE token_hash = $1 AND uses_left > 0 AND expires_at > now()
RETURNING group_id, household_id, email;

-- name: CreatePasswordReset :exec
INSERT INTO password_resets (user_id, token_hash, expires_at) VALUES ($1, $2, $3);

-- name: UsePasswordReset :one
UPDATE password_resets SET used_at = now()
WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now()
RETURNING user_id;
