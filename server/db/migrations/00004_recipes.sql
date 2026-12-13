-- +goose Up

-- Other households in the group can read a household's recipes. This flag
-- decides whether they can also edit them. "private" on a household means
-- that its recipes have no public views.
ALTER TABLE households
    ADD COLUMN lock_recipe_edits boolean NOT NULL DEFAULT true;

CREATE TABLE recipes (
    id                uuid             PRIMARY KEY DEFAULT uuidv7(),
    group_id          uuid             NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    household_id      uuid             NOT NULL,
    -- The owner. Null when the owner's account is deleted.
    user_id           uuid             REFERENCES users (id) ON DELETE SET NULL,
    name              text             NOT NULL CHECK (length(trim(name)) > 0),
    slug              text             NOT NULL CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    description       text             NOT NULL DEFAULT '',
    -- Times as the cook wrote them ("1 hour 30 minutes"), and in seconds
    -- when the text can be understood, for sorting and filtering.
    prep_time         text             NOT NULL DEFAULT '',
    perform_time      text             NOT NULL DEFAULT '',
    total_time        text             NOT NULL DEFAULT '',
    prep_seconds      integer          CHECK (prep_seconds >= 0),
    perform_seconds   integer          CHECK (perform_seconds >= 0),
    total_seconds     integer          CHECK (total_seconds >= 0),
    servings          double precision NOT NULL DEFAULT 0 CHECK (servings >= 0),
    -- A yield such as "24 cookies": yield_quantity 24, yield_text "cookies".
    yield_quantity    double precision NOT NULL DEFAULT 0 CHECK (yield_quantity >= 0),
    yield_text        text             NOT NULL DEFAULT '',
    source_url        text             NOT NULL DEFAULT '',
    nutrition         jsonb            NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(nutrition) = 'object'),
    extras            jsonb            NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(extras) = 'object'),
    is_public         boolean          NOT NULL DEFAULT true,
    show_nutrition    boolean          NOT NULL DEFAULT false,
    show_assets       boolean          NOT NULL DEFAULT false,
    landscape_view    boolean          NOT NULL DEFAULT false,
    disable_comments  boolean          NOT NULL DEFAULT false,
    -- Only the owner can edit a locked recipe.
    locked            boolean          NOT NULL DEFAULT false,
    created_at        timestamptz      NOT NULL DEFAULT now(),
    updated_at        timestamptz      NOT NULL DEFAULT now(),
    CONSTRAINT recipes_group_slug_key UNIQUE (group_id, slug),
    UNIQUE (id, group_id),
    FOREIGN KEY (household_id, group_id) REFERENCES households (id, group_id) ON DELETE CASCADE
);
CREATE INDEX recipes_household_idx ON recipes (household_id);
CREATE INDEX recipes_user_idx ON recipes (user_id);
CREATE INDEX recipes_group_name_idx ON recipes (group_id, search_norm(name), id);
CREATE INDEX recipes_group_created_idx ON recipes (group_id, created_at, id);
CREATE INDEX recipes_name_trgm_idx ON recipes USING gin (search_norm(name) gin_trgm_ops);
CREATE INDEX recipes_description_trgm_idx ON recipes USING gin (search_norm(description) gin_trgm_ops);

CREATE TABLE recipe_ingredients (
    id                    uuid             PRIMARY KEY DEFAULT uuidv7(),
    recipe_id             uuid             NOT NULL,
    group_id              uuid             NOT NULL,
    position              integer          NOT NULL,
    -- A section heading shown above this ingredient.
    title                 text             NOT NULL DEFAULT '',
    quantity              double precision CHECK (quantity >= 0),
    unit_id               uuid,
    food_id               uuid,
    note                  text             NOT NULL DEFAULT '',
    -- The line as it was before it was parsed into quantity, unit and food.
    original_text         text             NOT NULL DEFAULT '',
    -- Another recipe used as an ingredient.
    referenced_recipe_id  uuid,
    FOREIGN KEY (recipe_id, group_id) REFERENCES recipes (id, group_id) ON DELETE CASCADE,
    FOREIGN KEY (unit_id, group_id) REFERENCES units (id, group_id) ON DELETE SET NULL (unit_id),
    FOREIGN KEY (food_id, group_id) REFERENCES foods (id, group_id) ON DELETE SET NULL (food_id),
    FOREIGN KEY (referenced_recipe_id, group_id) REFERENCES recipes (id, group_id)
        ON DELETE SET NULL (referenced_recipe_id),
    UNIQUE (recipe_id, position)
);
CREATE INDEX recipe_ingredients_food_idx ON recipe_ingredients (food_id);
CREATE INDEX recipe_ingredients_unit_idx ON recipe_ingredients (unit_id);
CREATE INDEX recipe_ingredients_reference_idx ON recipe_ingredients (referenced_recipe_id);

CREATE TABLE recipe_instructions (
    id                uuid    PRIMARY KEY DEFAULT uuidv7(),
    recipe_id         uuid    NOT NULL REFERENCES recipes (id) ON DELETE CASCADE,
    position          integer NOT NULL,
    -- A section heading shown above this step.
    title             text    NOT NULL DEFAULT '',
    summary           text    NOT NULL DEFAULT '',
    text              text    NOT NULL DEFAULT '',
    duration_seconds  integer CHECK (duration_seconds >= 0),
    UNIQUE (recipe_id, position)
);

-- The ingredients a step uses.
CREATE TABLE recipe_instruction_ingredients (
    instruction_id  uuid NOT NULL REFERENCES recipe_instructions (id) ON DELETE CASCADE,
    ingredient_id   uuid NOT NULL REFERENCES recipe_ingredients (id) ON DELETE CASCADE,
    PRIMARY KEY (instruction_id, ingredient_id)
);
CREATE INDEX recipe_instruction_ingredients_ingredient_idx ON recipe_instruction_ingredients (ingredient_id);

CREATE TABLE recipe_notes (
    id         uuid    PRIMARY KEY DEFAULT uuidv7(),
    recipe_id  uuid    NOT NULL REFERENCES recipes (id) ON DELETE CASCADE,
    position   integer NOT NULL,
    title      text    NOT NULL DEFAULT '',
    text       text    NOT NULL DEFAULT '',
    UNIQUE (recipe_id, position)
);

CREATE TABLE recipe_tags (
    recipe_id  uuid NOT NULL,
    tag_id     uuid NOT NULL,
    group_id   uuid NOT NULL,
    PRIMARY KEY (recipe_id, tag_id),
    FOREIGN KEY (recipe_id, group_id) REFERENCES recipes (id, group_id) ON DELETE CASCADE,
    FOREIGN KEY (tag_id, group_id) REFERENCES tags (id, group_id) ON DELETE CASCADE
);
CREATE INDEX recipe_tags_tag_idx ON recipe_tags (tag_id);

CREATE TABLE recipe_categories (
    recipe_id    uuid NOT NULL,
    category_id  uuid NOT NULL,
    group_id     uuid NOT NULL,
    PRIMARY KEY (recipe_id, category_id),
    FOREIGN KEY (recipe_id, group_id) REFERENCES recipes (id, group_id) ON DELETE CASCADE,
    FOREIGN KEY (category_id, group_id) REFERENCES categories (id, group_id) ON DELETE CASCADE
);
CREATE INDEX recipe_categories_category_idx ON recipe_categories (category_id);

CREATE TABLE recipe_tools (
    recipe_id  uuid NOT NULL,
    tool_id    uuid NOT NULL,
    group_id   uuid NOT NULL,
    PRIMARY KEY (recipe_id, tool_id),
    FOREIGN KEY (recipe_id, group_id) REFERENCES recipes (id, group_id) ON DELETE CASCADE,
    FOREIGN KEY (tool_id, group_id) REFERENCES tools (id, group_id) ON DELETE CASCADE
);
CREATE INDEX recipe_tools_tool_idx ON recipe_tools (tool_id);

-- +goose Down
DROP TABLE recipe_tools;
DROP TABLE recipe_categories;
DROP TABLE recipe_tags;
DROP TABLE recipe_notes;
DROP TABLE recipe_instruction_ingredients;
DROP TABLE recipe_instructions;
DROP TABLE recipe_ingredients;
DROP TABLE recipes;
ALTER TABLE households DROP COLUMN lock_recipe_edits;
