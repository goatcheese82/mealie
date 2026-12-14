-- +goose Up

-- A batch is a list of web addresses that one person asked the server to
-- import. A worker imports each address after the request returns.
CREATE TABLE recipe_import_batches (
    id                 uuid        PRIMARY KEY DEFAULT uuidv7(),
    group_id           uuid        NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    household_id       uuid        NOT NULL,
    -- The person who asked. The recipes become theirs.
    user_id            uuid        REFERENCES users (id) ON DELETE SET NULL,
    import_tags        boolean     NOT NULL DEFAULT false,
    import_categories  boolean     NOT NULL DEFAULT false,
    created_at         timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (household_id, group_id) REFERENCES households (id, group_id) ON DELETE CASCADE
);
CREATE INDEX recipe_import_batches_household_idx ON recipe_import_batches (household_id, created_at DESC);
CREATE INDEX recipe_import_batches_user_idx ON recipe_import_batches (user_id);

CREATE TABLE recipe_import_items (
    id            uuid        PRIMARY KEY DEFAULT uuidv7(),
    batch_id      uuid        NOT NULL REFERENCES recipe_import_batches (id) ON DELETE CASCADE,
    position      integer     NOT NULL,
    url           text        NOT NULL,
    status        text        NOT NULL DEFAULT 'pending'
                  CHECK (status IN ('pending', 'running', 'done', 'failed')),
    recipe_id     uuid        REFERENCES recipes (id) ON DELETE SET NULL,
    warnings      text[]      NOT NULL DEFAULT '{}',
    -- Why the import failed. Empty for the other states.
    error_code    text        NOT NULL DEFAULT '',
    -- The HTTP status of the site's answer, when that is why it failed.
    error_status  integer     NOT NULL DEFAULT 0,
    started_at    timestamptz,
    finished_at   timestamptz,
    UNIQUE (batch_id, position)
);
CREATE INDEX recipe_import_items_recipe_idx ON recipe_import_items (recipe_id);
CREATE INDEX recipe_import_items_waiting_idx ON recipe_import_items (batch_id) WHERE status IN ('pending', 'running');

-- +goose Down
DROP TABLE recipe_import_items;
DROP TABLE recipe_import_batches;
