-- +goose Up

-- A cookbook is a named filter for the recipes of the group, such as
-- "Quick dinners". It has no list of recipes of its own: a recipe is in
-- the cookbook when it passes the filter. A cookbook belongs to a
-- household, and the whole group can read it.
CREATE TABLE cookbooks (
    id            uuid        PRIMARY KEY DEFAULT uuidv7(),
    group_id      uuid        NOT NULL,
    household_id  uuid        NOT NULL,
    name          text        NOT NULL CHECK (length(trim(name)) > 0),
    slug          text        NOT NULL CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    description   text        NOT NULL DEFAULT '',
    -- The place among the cookbooks of the household. From 0.
    position      integer     NOT NULL DEFAULT 0,
    -- For the pages that need no sign-in. No page uses it yet.
    is_public     boolean     NOT NULL DEFAULT false,
    -- An expression in the filter language of the recipe list. Empty is
    -- all recipes.
    filter        text        NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (household_id, group_id) REFERENCES households (id, group_id) ON DELETE CASCADE,
    CONSTRAINT cookbooks_group_slug_key UNIQUE (group_id, slug)
);
CREATE INDEX cookbooks_household_idx ON cookbooks (household_id, position);

-- +goose Down
DROP TABLE cookbooks;
