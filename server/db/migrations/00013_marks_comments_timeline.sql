-- +goose Up

-- What one person thinks of one recipe: a rating, a favourite, or the
-- two. The rating of a recipe is the average of the ratings of its group.
CREATE TABLE recipe_marks (
    user_id     uuid             NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    recipe_id   uuid             NOT NULL,
    group_id    uuid             NOT NULL,
    -- From 0.5 to 5 in steps of a half. Null is no rating.
    rating      double precision CHECK (rating BETWEEN 0.5 AND 5 AND rating * 2 = trunc(rating * 2)),
    favorite    boolean          NOT NULL DEFAULT false,
    created_at  timestamptz      NOT NULL DEFAULT now(),
    updated_at  timestamptz      NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, recipe_id),
    FOREIGN KEY (recipe_id, group_id) REFERENCES recipes (id, group_id) ON DELETE CASCADE
);
CREATE INDEX recipe_marks_recipe_idx ON recipe_marks (recipe_id);

-- A comment of a person on a recipe. The whole group reads it.
CREATE TABLE recipe_comments (
    id          uuid        PRIMARY KEY DEFAULT uuidv7(),
    group_id    uuid        NOT NULL,
    recipe_id   uuid        NOT NULL,
    -- Null when the account is deleted. The comment stays.
    user_id     uuid        REFERENCES users (id) ON DELETE SET NULL,
    body        text        NOT NULL CHECK (length(trim(body)) > 0),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (recipe_id, group_id) REFERENCES recipes (id, group_id) ON DELETE CASCADE
);
CREATE INDEX recipe_comments_recipe_idx ON recipe_comments (recipe_id, created_at, id);

-- An entry of the timeline of a recipe. 'made' says that a household made
-- the recipe at happened_at, and the latest one is the "last made" of the
-- recipe for that household. 'note' is free text. The timeline also shows
-- when a recipe was added, and that comes from the recipe itself.
CREATE TABLE recipe_events (
    id            uuid        PRIMARY KEY DEFAULT uuidv7(),
    group_id      uuid        NOT NULL,
    recipe_id     uuid        NOT NULL,
    -- The household that made the recipe, or that wrote the note.
    household_id  uuid        NOT NULL,
    -- Null when the account is deleted, and for an entry from the meal plan
    -- of a person who is not there any more.
    user_id       uuid        REFERENCES users (id) ON DELETE SET NULL,
    kind          text        NOT NULL CHECK (kind IN ('made', 'note')),
    -- The meal that the recipe was made for. Null when nobody said.
    meal          text
        CONSTRAINT recipe_events_meal_name_check
        CHECK (meal IN ('breakfast', 'lunch', 'dinner', 'side', 'snack', 'drink', 'dessert')),
    message       text        NOT NULL DEFAULT '',
    happened_at   timestamptz NOT NULL DEFAULT now(),
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT recipe_events_note_check CHECK (kind <> 'note' OR length(trim(message)) > 0),
    CONSTRAINT recipe_events_made_meal_check CHECK (kind = 'made' OR meal IS NULL),
    FOREIGN KEY (recipe_id, group_id) REFERENCES recipes (id, group_id) ON DELETE CASCADE,
    FOREIGN KEY (household_id, group_id) REFERENCES households (id, group_id) ON DELETE CASCADE
);
CREATE INDEX recipe_events_group_idx ON recipe_events (group_id, happened_at DESC, id DESC);
CREATE INDEX recipe_events_recipe_idx ON recipe_events (recipe_id, household_id, kind, happened_at DESC);

-- +goose Down
DROP TABLE recipe_events;
DROP TABLE recipe_comments;
DROP TABLE recipe_marks;
