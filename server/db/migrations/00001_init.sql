-- +goose Up
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS unaccent;

-- instance holds one row that identifies this installation.
CREATE TABLE instance (
    id          uuid        PRIMARY KEY DEFAULT uuidv7(),
    singleton   boolean     NOT NULL DEFAULT true UNIQUE CHECK (singleton),
    created_at  timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE instance;
