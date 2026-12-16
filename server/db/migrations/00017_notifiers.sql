-- +goose Up

-- A notifier tells a chat or push service when something happens in its
-- household, such as a new recipe. The address is a Shoutrrr address, and
-- it has the secret of the service in it. So the API takes it and never
-- gives it back.
CREATE TABLE notifiers (
    id            uuid        PRIMARY KEY DEFAULT uuidv7(),
    group_id      uuid        NOT NULL,
    household_id  uuid        NOT NULL,
    name          text        NOT NULL CHECK (length(trim(name)) > 0),
    url           text        NOT NULL CHECK (url ~ '^[a-z][a-z0-9+]*:'),
    enabled       boolean     NOT NULL DEFAULT true,
    -- The kinds of events that the notifier gets, such as 'recipe.created'.
    events        text[]      NOT NULL DEFAULT '{}',
    -- How the last message to the notifier ended. last_problem is empty
    -- when the service took the message, and if not: 'blocked' (the server
    -- must not connect to the address) or 'failed'. last_detail is the
    -- error of the service, without the secrets of the address.
    last_sent_at  timestamptz,
    last_problem  text        NOT NULL DEFAULT '' CHECK (last_problem IN ('', 'blocked', 'failed')),
    last_detail   text        NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (household_id, group_id) REFERENCES households (id, group_id) ON DELETE CASCADE
);
CREATE INDEX notifiers_household_idx ON notifiers (household_id, name, id);

-- +goose Down
DROP TABLE notifiers;
