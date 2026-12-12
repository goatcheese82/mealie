-- name: SetRecipeImageVersion :one
UPDATE recipes SET image_version = sqlc.narg('image_version'), updated_at = now()
WHERE id = @id AND group_id = @group_id
RETURNING *;

-- name: ListRecipeAssets :many
SELECT * FROM recipe_assets WHERE recipe_id = $1 ORDER BY created_at, id;

-- name: CountRecipeAssets :one
SELECT count(*) FROM recipe_assets WHERE recipe_id = $1;

-- name: GetRecipeAsset :one
SELECT * FROM recipe_assets WHERE id = @id AND recipe_id = @recipe_id;

-- name: CreateRecipeAsset :one
INSERT INTO recipe_assets (id, recipe_id, name, file_name, size_bytes)
VALUES (@id, @recipe_id, @name, @file_name, @size_bytes)
RETURNING *;

-- name: DeleteRecipeAsset :execrows
DELETE FROM recipe_assets WHERE id = @id AND recipe_id = @recipe_id;
