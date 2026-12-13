-- +goose Up

-- A batch can ask a language model to read a page that has no recipe data.
ALTER TABLE recipe_import_batches
    ADD COLUMN use_ai boolean NOT NULL DEFAULT false;

-- An item is a web page, a video on the web, the photos of one recipe, or
-- one document. The files of photos and documents wait in the data folder,
-- in imports/<item id>, until the item is done.
ALTER TABLE recipe_import_items
    ADD COLUMN kind  text   NOT NULL DEFAULT 'url'
        CHECK (kind IN ('url', 'video', 'images', 'document')),
    -- The names of the uploaded files, as the person gave them.
    ADD COLUMN files text[] NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE recipe_import_items DROP COLUMN files, DROP COLUMN kind;
ALTER TABLE recipe_import_batches DROP COLUMN use_ai;
