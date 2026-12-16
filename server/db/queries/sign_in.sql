-- name: CreateExternalUser :one
-- A person whose password another system checks: LDAP, an OpenID Connect
-- provider or a reverse proxy. An admin gets every permission.
INSERT INTO users (
    group_id, household_id, email, username, full_name, auth_method,
    is_admin, can_manage_group, can_manage_household, can_invite, can_organize
) VALUES (
    @group_id, @household_id, @email, @username, @full_name, @auth_method,
    @is_admin, @is_admin, @is_admin, @is_admin, @is_admin
)
RETURNING *;

-- name: SetUserAdmin :one
UPDATE users SET is_admin = @is_admin, updated_at = now() WHERE id = @id
RETURNING *;

-- name: SignupHousehold :one
-- The household that new people from another sign-in system join: the one
-- with the names, or else the oldest group and its oldest household.
SELECT h.id AS household_id, h.group_id
FROM households h
JOIN groups g ON g.id = h.group_id
WHERE (@group_name::text = '' OR lower(g.name) = lower(@group_name::text))
  AND (@household_name::text = '' OR lower(h.name) = lower(@household_name::text))
ORDER BY g.created_at, g.id, h.created_at, h.id
LIMIT 1;

-- name: CreateOIDCSignIn :exec
INSERT INTO oidc_sign_ins (state_hash, nonce, verifier, redirect_to, expires_at)
VALUES ($1, $2, $3, $4, $5);

-- name: TakeOIDCSignIn :one
DELETE FROM oidc_sign_ins WHERE state_hash = $1 AND expires_at > now()
RETURNING nonce, verifier, redirect_to;

-- name: DeleteExpiredOIDCSignIns :exec
DELETE FROM oidc_sign_ins WHERE expires_at <= now();
