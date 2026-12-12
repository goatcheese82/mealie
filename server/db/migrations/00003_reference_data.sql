-- +goose Up

-- search_norm folds case and accents so that names compare and search the
-- same way everywhere. It is IMMUTABLE so indexes can use it.
-- +goose StatementBegin
CREATE FUNCTION search_norm(text) RETURNS text
    LANGUAGE sql IMMUTABLE PARALLEL SAFE STRICT
    RETURN lower(public.unaccent('public.unaccent'::regdictionary, $1));
-- +goose StatementEnd

-- search_rank orders search results: 0 for an exact match or no query, 1 when
-- the name starts with the query, 2 for any other match.
-- +goose StatementBegin
CREATE FUNCTION search_rank(name text, q text) RETURNS integer
    LANGUAGE sql IMMUTABLE PARALLEL SAFE STRICT
    RETURN CASE
        WHEN q = '' OR search_norm(name) = search_norm(q) THEN 0
        WHEN starts_with(search_norm(name), search_norm(q)) THEN 1
        ELSE 2
    END;
-- +goose StatementEnd

-- Labels group foods and, later, shopping list items.
CREATE TABLE labels (
    id          uuid        PRIMARY KEY DEFAULT uuidv7(),
    group_id    uuid        NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    name        text        NOT NULL CHECK (length(trim(name)) > 0),
    color       text        NOT NULL DEFAULT '#959595' CHECK (color ~ '^#[0-9A-Fa-f]{6}$'),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT labels_group_name_key UNIQUE (group_id, name),
    UNIQUE (id, group_id)
);

-- Tags, categories and tools organize recipes. A group shares them.
CREATE TABLE tags (
    id          uuid        PRIMARY KEY DEFAULT uuidv7(),
    group_id    uuid        NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    name        text        NOT NULL CHECK (length(trim(name)) > 0),
    slug        text        NOT NULL CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT tags_group_slug_key UNIQUE (group_id, slug),
    UNIQUE (id, group_id)
);
CREATE INDEX tags_name_trgm_idx ON tags USING gin (search_norm(name) gin_trgm_ops);

CREATE TABLE categories (
    id          uuid        PRIMARY KEY DEFAULT uuidv7(),
    group_id    uuid        NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    name        text        NOT NULL CHECK (length(trim(name)) > 0),
    slug        text        NOT NULL CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT categories_group_slug_key UNIQUE (group_id, slug),
    UNIQUE (id, group_id)
);
CREATE INDEX categories_name_trgm_idx ON categories USING gin (search_norm(name) gin_trgm_ops);

CREATE TABLE tools (
    id          uuid        PRIMARY KEY DEFAULT uuidv7(),
    group_id    uuid        NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    name        text        NOT NULL CHECK (length(trim(name)) > 0),
    slug        text        NOT NULL CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT tools_group_slug_key UNIQUE (group_id, slug),
    UNIQUE (id, group_id)
);
CREATE INDEX tools_name_trgm_idx ON tools USING gin (search_norm(name) gin_trgm_ops);

-- The tools a household has. The group columns keep both sides in one group.
CREATE TABLE household_tools (
    household_id  uuid NOT NULL,
    tool_id       uuid NOT NULL,
    group_id      uuid NOT NULL,
    PRIMARY KEY (household_id, tool_id),
    FOREIGN KEY (household_id, group_id) REFERENCES households (id, group_id) ON DELETE CASCADE,
    FOREIGN KEY (tool_id, group_id) REFERENCES tools (id, group_id) ON DELETE CASCADE
);
CREATE INDEX household_tools_tool_idx ON household_tools (tool_id);

-- Units of measure for ingredients. Empty text means "none".
CREATE TABLE units (
    id                   uuid             PRIMARY KEY DEFAULT uuidv7(),
    group_id             uuid             NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    name                 text             NOT NULL CHECK (length(trim(name)) > 0),
    plural_name          text             NOT NULL DEFAULT '',
    description          text             NOT NULL DEFAULT '',
    abbreviation         text             NOT NULL DEFAULT '',
    plural_abbreviation  text             NOT NULL DEFAULT '',
    use_abbreviation     boolean          NOT NULL DEFAULT false,
    -- Show quantities as fractions (1/2) and not decimals (0.5).
    fraction             boolean          NOT NULL DEFAULT true,
    aliases              text[]           NOT NULL DEFAULT '{}',
    -- One of this unit equals standard_quantity of standard_unit. Both are
    -- set or both are null.
    standard_quantity    double precision CHECK (standard_quantity > 0),
    standard_unit        text             CHECK (standard_unit IN (
        'fluid_ounce', 'cup', 'ounce', 'pound', 'milliliter', 'liter', 'gram', 'kilogram')),
    created_at           timestamptz      NOT NULL DEFAULT now(),
    updated_at           timestamptz      NOT NULL DEFAULT now(),
    CONSTRAINT units_group_name_key UNIQUE (group_id, name),
    UNIQUE (id, group_id),
    CHECK ((standard_quantity IS NULL) = (standard_unit IS NULL))
);
CREATE INDEX units_name_trgm_idx ON units USING gin (search_norm(name) gin_trgm_ops);

-- Foods are the things ingredients name.
CREATE TABLE foods (
    id           uuid        PRIMARY KEY DEFAULT uuidv7(),
    group_id     uuid        NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    name         text        NOT NULL CHECK (length(trim(name)) > 0),
    plural_name  text        NOT NULL DEFAULT '',
    description  text        NOT NULL DEFAULT '',
    label_id     uuid,
    aliases      text[]      NOT NULL DEFAULT '{}',
    extras       jsonb       NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(extras) = 'object'),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT foods_group_name_key UNIQUE (group_id, name),
    UNIQUE (id, group_id),
    CONSTRAINT foods_label_fkey FOREIGN KEY (label_id, group_id)
        REFERENCES labels (id, group_id) ON DELETE SET NULL (label_id)
);
CREATE INDEX foods_name_trgm_idx ON foods USING gin (search_norm(name) gin_trgm_ops);
CREATE INDEX foods_label_idx ON foods (label_id);

-- The foods a household has.
CREATE TABLE household_foods (
    household_id  uuid NOT NULL,
    food_id       uuid NOT NULL,
    group_id      uuid NOT NULL,
    PRIMARY KEY (household_id, food_id),
    FOREIGN KEY (household_id, group_id) REFERENCES households (id, group_id) ON DELETE CASCADE,
    FOREIGN KEY (food_id, group_id) REFERENCES foods (id, group_id) ON DELETE CASCADE
);
CREATE INDEX household_foods_food_idx ON household_foods (food_id);

-- +goose Down
DROP TABLE household_foods;
DROP TABLE foods;
DROP TABLE units;
DROP TABLE household_tools;
DROP TABLE tools;
DROP TABLE categories;
DROP TABLE tags;
DROP TABLE labels;
DROP FUNCTION search_rank(text, text);
DROP FUNCTION search_norm(text);
