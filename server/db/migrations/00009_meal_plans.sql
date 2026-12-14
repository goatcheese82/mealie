-- +goose Up

-- An entry of a household's meal plan: a recipe, or only a title, for a
-- meal on one day. An entry with end_day is for a week and not for a
-- specific day: "sometime in this week". Its week starts on day.
CREATE TABLE meal_plan_entries (
    id            uuid             PRIMARY KEY DEFAULT uuidv7(),
    group_id      uuid             NOT NULL,
    household_id  uuid             NOT NULL,
    -- The person who added the entry. Null when the account is deleted.
    user_id       uuid             REFERENCES users (id) ON DELETE SET NULL,
    day           date             NOT NULL,
    end_day       date             CHECK (end_day = day + 6),
    entry_type    text             NOT NULL
        CHECK (entry_type IN ('breakfast', 'lunch', 'dinner', 'side', 'snack', 'drink', 'dessert')),
    -- The place in the list of its day, or in the list of its week. From 0.
    position      integer          NOT NULL DEFAULT 0,
    title         text             NOT NULL DEFAULT '',
    note          text             NOT NULL DEFAULT '',
    recipe_id     uuid,
    -- How many times the recipe is made: 2 is a double batch.
    recipe_scale  double precision NOT NULL DEFAULT 1 CHECK (recipe_scale > 0),
    created_at    timestamptz      NOT NULL DEFAULT now(),
    updated_at    timestamptz      NOT NULL DEFAULT now(),
    CONSTRAINT meal_plan_entries_content_check CHECK (recipe_id IS NOT NULL OR length(trim(title)) > 0),
    FOREIGN KEY (household_id, group_id) REFERENCES households (id, group_id) ON DELETE CASCADE,
    CONSTRAINT meal_plan_entries_recipe_fkey
        FOREIGN KEY (recipe_id, group_id) REFERENCES recipes (id, group_id) ON DELETE SET NULL (recipe_id)
);
CREATE INDEX meal_plan_entries_household_day_idx ON meal_plan_entries (household_id, day);
CREATE INDEX meal_plan_entries_recipe_idx ON meal_plan_entries (recipe_id) WHERE recipe_id IS NOT NULL;

-- A plan is also a record of what the household ate. When a recipe is
-- deleted, its entries stay, with the name of the recipe as their title.
-- +goose StatementBegin
CREATE FUNCTION meal_plan_keep_recipe_name() RETURNS trigger
    LANGUAGE plpgsql AS $$
BEGIN
    UPDATE meal_plan_entries
    SET title = CASE WHEN trim(title) = '' THEN OLD.name ELSE title END,
        recipe_id = NULL
    WHERE recipe_id = OLD.id;
    RETURN OLD;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER recipes_keep_meal_plan_name
    BEFORE DELETE ON recipes
    FOR EACH ROW EXECUTE FUNCTION meal_plan_keep_recipe_name();

-- A rule limits the recipes that the planner picks at random. A rule
-- without a weekday is for every day, and a rule without an entry type is
-- for every meal.
CREATE TABLE meal_plan_rules (
    id            uuid        PRIMARY KEY DEFAULT uuidv7(),
    group_id      uuid        NOT NULL,
    household_id  uuid        NOT NULL,
    weekday       text
        CHECK (weekday IN ('monday', 'tuesday', 'wednesday', 'thursday', 'friday', 'saturday', 'sunday')),
    entry_type    text
        CHECK (entry_type IN ('breakfast', 'lunch', 'dinner', 'side', 'snack', 'drink', 'dessert')),
    -- An expression in the filter language of the recipe list.
    filter        text        NOT NULL CHECK (length(trim(filter)) > 0),
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (household_id, group_id) REFERENCES households (id, group_id) ON DELETE CASCADE
);
CREATE INDEX meal_plan_rules_household_idx ON meal_plan_rules (household_id);

-- +goose Down
DROP TABLE meal_plan_rules;
DROP TRIGGER recipes_keep_meal_plan_name ON recipes;
DROP FUNCTION meal_plan_keep_recipe_name();
DROP TABLE meal_plan_entries;
