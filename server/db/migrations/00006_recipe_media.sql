-- +goose Up

-- The image files of a recipe are on disk, under DATA_DIR/recipes/<id>/images.
-- image_version changes on every upload, so that browsers can cache the
-- files for a long time. Null: the recipe has no image.
ALTER TABLE recipes ADD COLUMN image_version text;

-- An asset is a file that someone attached to a recipe. The file is on
-- disk, under DATA_DIR/recipes/<recipe id>/assets/<asset id>.
CREATE TABLE recipe_assets (
    id          uuid        PRIMARY KEY,
    recipe_id   uuid        NOT NULL REFERENCES recipes (id) ON DELETE CASCADE,
    name        text        NOT NULL CHECK (length(trim(name)) > 0),
    -- The name the file gets when someone downloads it.
    file_name   text        NOT NULL CHECK (length(trim(file_name)) > 0),
    size_bytes  bigint      NOT NULL CHECK (size_bytes >= 0),
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX recipe_assets_recipe_idx ON recipe_assets (recipe_id, created_at, id);

-- +goose Down
DROP TABLE recipe_assets;
ALTER TABLE recipes DROP COLUMN image_version;
