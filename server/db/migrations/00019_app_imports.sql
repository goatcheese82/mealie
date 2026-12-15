-- +goose Up

-- A batch can be the export file of another recipe app. Source names the
-- app, and is empty for the other batches.
ALTER TABLE recipe_import_batches
    ADD COLUMN source text NOT NULL DEFAULT '';

-- An item of kind "app" is one recipe of the file. The recipe and its
-- picture wait in the data folder, in imports/<item id>, until the item is
-- done. Its url is the name of the recipe.
ALTER TABLE recipe_import_items
    DROP CONSTRAINT recipe_import_items_kind_check,
    ADD CONSTRAINT recipe_import_items_kind_check
        CHECK (kind IN ('url', 'video', 'images', 'document', 'app'));

-- +goose Down
DELETE FROM recipe_import_items WHERE kind = 'app';
ALTER TABLE recipe_import_items
    DROP CONSTRAINT recipe_import_items_kind_check,
    ADD CONSTRAINT recipe_import_items_kind_check
        CHECK (kind IN ('url', 'video', 'images', 'document'));
ALTER TABLE recipe_import_batches DROP COLUMN source;
