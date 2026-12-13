-- +goose Up

-- A substitution says that a food can be replaced: by another food, by
-- what a note describes, or both. A food carries the substitutions that
-- hold in every recipe.
CREATE TABLE food_substitutions (
    id                  uuid    PRIMARY KEY DEFAULT uuidv7(),
    food_id             uuid    NOT NULL,
    group_id            uuid    NOT NULL,
    substitute_food_id  uuid,
    note                text    NOT NULL DEFAULT '',
    position            integer NOT NULL,
    FOREIGN KEY (food_id, group_id) REFERENCES foods (id, group_id) ON DELETE CASCADE,
    FOREIGN KEY (substitute_food_id, group_id) REFERENCES foods (id, group_id) ON DELETE CASCADE,
    CONSTRAINT food_substitutions_not_itself CHECK (food_id <> substitute_food_id),
    CONSTRAINT food_substitutions_food_or_note CHECK (substitute_food_id IS NOT NULL OR note <> ''),
    UNIQUE (food_id, substitute_food_id)
);
CREATE INDEX food_substitutions_substitute_idx ON food_substitutions (substitute_food_id);

-- An ingredient line carries the substitutions that hold in its recipe only.
ALTER TABLE recipe_ingredients ADD UNIQUE (id, group_id);

CREATE TABLE recipe_ingredient_substitutions (
    id                  uuid    PRIMARY KEY DEFAULT uuidv7(),
    ingredient_id       uuid    NOT NULL,
    group_id            uuid    NOT NULL,
    substitute_food_id  uuid,
    note                text    NOT NULL DEFAULT '',
    position            integer NOT NULL,
    FOREIGN KEY (ingredient_id, group_id) REFERENCES recipe_ingredients (id, group_id) ON DELETE CASCADE,
    FOREIGN KEY (substitute_food_id, group_id) REFERENCES foods (id, group_id) ON DELETE CASCADE,
    CONSTRAINT recipe_ingredient_substitutions_food_or_note CHECK (substitute_food_id IS NOT NULL OR note <> '')
);
CREATE INDEX recipe_ingredient_substitutions_ingredient_idx ON recipe_ingredient_substitutions (ingredient_id);
CREATE INDEX recipe_ingredient_substitutions_substitute_idx ON recipe_ingredient_substitutions (substitute_food_id);

-- +goose Down
DROP TABLE recipe_ingredient_substitutions;
ALTER TABLE recipe_ingredients DROP CONSTRAINT recipe_ingredients_id_group_id_key;
DROP TABLE food_substitutions;
