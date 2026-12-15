-- +goose Up

-- A recipe action is a button on the recipe page that a household makes
-- for itself. A "link" action opens an address in the browser, with parts
-- of the recipe in it. A "post" action lets the server send the recipe to
-- an address.
CREATE TABLE recipe_actions (
    id            uuid        PRIMARY KEY DEFAULT uuidv7(),
    group_id      uuid        NOT NULL,
    household_id  uuid        NOT NULL,
    kind          text        NOT NULL CHECK (kind IN ('link', 'post')),
    title         text        NOT NULL CHECK (length(trim(title)) > 0),
    url           text        NOT NULL CHECK (url ~* '^https?://'),
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (household_id, group_id) REFERENCES households (id, group_id) ON DELETE CASCADE
);
CREATE INDEX recipe_actions_household_idx ON recipe_actions (household_id, title, id);

-- A webhook gets the meal plan of the day of its household each day, at
-- a time of day in the time zone of the server.
CREATE TABLE webhooks (
    id            uuid        PRIMARY KEY DEFAULT uuidv7(),
    group_id      uuid        NOT NULL,
    household_id  uuid        NOT NULL,
    name          text        NOT NULL CHECK (length(trim(name)) > 0),
    url           text        NOT NULL CHECK (url ~* '^https?://'),
    enabled       boolean     NOT NULL DEFAULT true,
    -- The time of day as minutes after midnight, in the time zone of the
    -- server.
    run_minute    smallint    NOT NULL CHECK (run_minute BETWEEN 0 AND 1439),
    -- The last day for which the server looked at the webhook. The server
    -- sends to a webhook one time a day.
    last_run_on   date,
    -- How the last send to the webhook ended. last_problem is empty when
    -- the address took the data, and if not: 'blocked' (the server must
    -- not connect to the address), 'status' (the address answered with
    -- last_status) or 'unreachable'.
    last_sent_at  timestamptz,
    last_problem  text        NOT NULL DEFAULT '' CHECK (last_problem IN ('', 'blocked', 'status', 'unreachable')),
    last_status   integer     NOT NULL DEFAULT 0,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (household_id, group_id) REFERENCES households (id, group_id) ON DELETE CASCADE
);
CREATE INDEX webhooks_household_idx ON webhooks (household_id, run_minute, id);
CREATE INDEX webhooks_due_idx ON webhooks (run_minute) WHERE enabled;

-- +goose Down
DROP TABLE webhooks;
DROP TABLE recipe_actions;
