-- +goose Up

-- A shopping list of a household. All members of the household read and
-- change it.
CREATE TABLE shopping_lists (
    id            uuid        PRIMARY KEY DEFAULT uuidv7(),
    group_id      uuid        NOT NULL,
    household_id  uuid        NOT NULL,
    -- The person who made the list. Null when the account is deleted.
    user_id       uuid        REFERENCES users (id) ON DELETE SET NULL,
    name          text        NOT NULL CHECK (length(trim(name)) > 0),
    created_at    timestamptz NOT NULL DEFAULT now(),
    -- Also changes when an item of the list changes.
    updated_at    timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (household_id, group_id) REFERENCES households (id, group_id) ON DELETE CASCADE,
    UNIQUE (id, group_id)
);
CREATE INDEX shopping_lists_household_idx ON shopping_lists (household_id);

-- One line of a list: a food, or only a note such as "paper towels".
CREATE TABLE shopping_list_items (
    id          uuid             PRIMARY KEY DEFAULT uuidv7(),
    list_id     uuid             NOT NULL,
    group_id    uuid             NOT NULL,
    -- The place in the list. Items show in this order below their label.
    position    integer          NOT NULL DEFAULT 0,
    checked     boolean          NOT NULL DEFAULT false,
    -- 0 means that the item has no amount.
    quantity    double precision NOT NULL DEFAULT 0 CHECK (quantity >= 0),
    unit_id     uuid,
    food_id     uuid,
    -- The label that a person gave to the item. Null: the label of the food.
    label_id    uuid,
    note        text             NOT NULL DEFAULT '',
    created_at  timestamptz      NOT NULL DEFAULT now(),
    updated_at  timestamptz      NOT NULL DEFAULT now(),
    CONSTRAINT shopping_list_items_content_check CHECK (food_id IS NOT NULL OR length(trim(note)) > 0),
    FOREIGN KEY (list_id, group_id) REFERENCES shopping_lists (id, group_id) ON DELETE CASCADE,
    CONSTRAINT shopping_list_items_unit_fkey
        FOREIGN KEY (unit_id, group_id) REFERENCES units (id, group_id) ON DELETE SET NULL (unit_id),
    CONSTRAINT shopping_list_items_food_fkey
        FOREIGN KEY (food_id, group_id) REFERENCES foods (id, group_id) ON DELETE SET NULL (food_id),
    CONSTRAINT shopping_list_items_label_fkey
        FOREIGN KEY (label_id, group_id) REFERENCES labels (id, group_id) ON DELETE SET NULL (label_id),
    UNIQUE (id, group_id)
);
CREATE INDEX shopping_list_items_list_idx ON shopping_list_items (list_id, position);
CREATE INDEX shopping_list_items_food_idx ON shopping_list_items (food_id) WHERE food_id IS NOT NULL;
CREATE INDEX shopping_list_items_unit_idx ON shopping_list_items (unit_id) WHERE unit_id IS NOT NULL;
CREATE INDEX shopping_list_items_label_idx ON shopping_list_items (label_id) WHERE label_id IS NOT NULL;

-- An item without a note keeps the name of its food when the food is
-- deleted, so the list does not lose a line.
-- +goose StatementBegin
CREATE FUNCTION shopping_list_keep_food_name() RETURNS trigger
    LANGUAGE plpgsql AS $$
BEGIN
    UPDATE shopping_list_items
    SET note = CASE WHEN trim(note) = '' THEN OLD.name ELSE note END,
        food_id = NULL
    WHERE food_id = OLD.id;
    RETURN OLD;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER foods_keep_shopping_list_name
    BEFORE DELETE ON foods
    FOR EACH ROW EXECUTE FUNCTION shopping_list_keep_food_name();

-- The part of an item that comes from a recipe. The recipes of a list are
-- the recipes of its items that are not checked. When the recipe goes off
-- the list, the item loses this part of its quantity.
CREATE TABLE shopping_list_item_recipes (
    item_id    uuid             NOT NULL,
    recipe_id  uuid             NOT NULL,
    group_id   uuid             NOT NULL,
    -- The quantity for one batch of the recipe, in the unit of the item.
    quantity   double precision NOT NULL DEFAULT 0 CHECK (quantity >= 0),
    -- How many batches of the recipe are on the list.
    scale      double precision NOT NULL DEFAULT 1 CHECK (scale > 0),
    -- The note of the line in the recipe.
    note       text             NOT NULL DEFAULT '',
    PRIMARY KEY (item_id, recipe_id),
    FOREIGN KEY (item_id, group_id) REFERENCES shopping_list_items (id, group_id) ON DELETE CASCADE,
    CONSTRAINT shopping_list_item_recipes_recipe_fkey
        FOREIGN KEY (recipe_id, group_id) REFERENCES recipes (id, group_id) ON DELETE CASCADE
);
CREATE INDEX shopping_list_item_recipes_recipe_idx ON shopping_list_item_recipes (recipe_id);

-- The order of the labels on one list, as the aisles of a shop. A label
-- without a row comes after the labels with a row.
CREATE TABLE shopping_list_labels (
    list_id   uuid    NOT NULL,
    label_id  uuid    NOT NULL,
    group_id  uuid    NOT NULL,
    position  integer NOT NULL,
    PRIMARY KEY (list_id, label_id),
    FOREIGN KEY (list_id, group_id) REFERENCES shopping_lists (id, group_id) ON DELETE CASCADE,
    FOREIGN KEY (label_id, group_id) REFERENCES labels (id, group_id) ON DELETE CASCADE
);

-- +goose Down
DROP TABLE shopping_list_labels;
DROP TABLE shopping_list_item_recipes;
DROP TRIGGER foods_keep_shopping_list_name ON foods;
DROP FUNCTION shopping_list_keep_food_name();
DROP TABLE shopping_list_items;
DROP TABLE shopping_lists;
