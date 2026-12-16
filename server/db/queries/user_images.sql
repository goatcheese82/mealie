-- name: SetUserImage :exec
INSERT INTO user_images (user_id, data, version)
VALUES (@user_id, @data, @version)
ON CONFLICT (user_id) DO UPDATE
SET data = EXCLUDED.data, version = EXCLUDED.version, updated_at = now();

-- name: DeleteUserImage :execrows
DELETE FROM user_images WHERE user_id = $1;

-- name: GetUserImageVersion :one
SELECT version FROM user_images WHERE user_id = $1;

-- name: GetUserImage :one
-- The picture of a user of the group. A user of another group has none here.
SELECT i.data, i.version, i.updated_at
FROM user_images i
JOIN users u ON u.id = i.user_id
WHERE i.user_id = @user_id AND u.group_id = @group_id;
