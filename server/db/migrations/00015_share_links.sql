-- +goose Up

-- A share link lets a person who is not signed in read one recipe until
-- the link ends. The token in the address is all that the person has. It
-- is not hashed, because the people of the group must be able to copy the
-- address again.
CREATE TABLE recipe_share_links (
    id          uuid        PRIMARY KEY DEFAULT uuidv7(),
    group_id    uuid        NOT NULL,
    recipe_id   uuid        NOT NULL,
    token       text        NOT NULL UNIQUE CHECK (length(token) >= 32),
    -- The person who made the link. Null when the account is deleted.
    user_id     uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    expires_at  timestamptz NOT NULL,
    FOREIGN KEY (recipe_id, group_id) REFERENCES recipes (id, group_id) ON DELETE CASCADE
);
CREATE INDEX recipe_share_links_recipe_idx ON recipe_share_links (recipe_id, created_at);
CREATE INDEX recipe_share_links_expires_idx ON recipe_share_links (expires_at);

-- +goose Down
DROP TABLE recipe_share_links;
