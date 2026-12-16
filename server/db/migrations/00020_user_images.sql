-- +goose Up

-- The picture of a user: one small square WebP file. It is in the database
-- and not in the data folder, so a backup has it and it goes with the user.
CREATE TABLE user_images (
    user_id    uuid        PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    data       bytea       NOT NULL,
    version    text        NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE user_images;
