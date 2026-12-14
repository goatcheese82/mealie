-- +goose Up

-- The calendar feed of a household's meal plan. A calendar app cannot sign
-- in, so the token in the address of the feed is all that it has. The
-- token is not hashed, because the members of the household must be able
-- to read the address again for a second phone. A household without a row
-- has no feed.
CREATE TABLE meal_plan_feeds (
    household_id  uuid        PRIMARY KEY,
    group_id      uuid        NOT NULL,
    token         text        NOT NULL UNIQUE CHECK (length(token) >= 32),
    -- The person who made the address. Null when the account is deleted.
    user_id       uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (household_id, group_id) REFERENCES households (id, group_id) ON DELETE CASCADE
);

-- +goose Down
DROP TABLE meal_plan_feeds;
