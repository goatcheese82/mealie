-- +goose Up

-- The Microsoft account that a household connected, for Microsoft To Do.
-- The refresh token lets the server ask Microsoft for an access token. The
-- API takes no token and never gives this one back.
CREATE TABLE todo_accounts (
    id             uuid        PRIMARY KEY DEFAULT uuidv7(),
    group_id       uuid        NOT NULL,
    -- A household has one account.
    household_id   uuid        NOT NULL UNIQUE,
    -- The person who connected the account. Null when that account is deleted.
    user_id        uuid        REFERENCES users (id) ON DELETE SET NULL,
    -- The name that Microsoft gives for the account, such as its email address.
    account_name   text        NOT NULL DEFAULT '',
    -- The id that Microsoft gives for the account. The same id after a new
    -- sign-in means the same account, which keeps its links.
    subject        text        NOT NULL DEFAULT '',
    refresh_token  text        NOT NULL,
    -- 'sign_in': Microsoft takes the refresh token no more, so a person
    -- must connect the account again.
    problem        text        NOT NULL DEFAULT '' CHECK (problem IN ('', 'sign_in')),
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (household_id, group_id) REFERENCES households (id, group_id) ON DELETE CASCADE,
    UNIQUE (id, household_id)
);

-- A link keeps a shopping list and a list of Microsoft To Do the same.
CREATE TABLE todo_links (
    id                       uuid        PRIMARY KEY DEFAULT uuidv7(),
    group_id                 uuid        NOT NULL,
    household_id             uuid        NOT NULL,
    account_id               uuid        NOT NULL,
    -- A shopping list has one link.
    list_id                  uuid        NOT NULL UNIQUE,
    -- The list in Microsoft To Do, and its name when the link was made.
    todo_list_id             text        NOT NULL CHECK (length(todo_list_id) > 0),
    todo_list_name           text        NOT NULL DEFAULT '',
    -- The address that gives the changes of the tasks after the last look.
    -- Empty before the first look, which reads all tasks.
    delta_link               text        NOT NULL DEFAULT '',
    -- The subscription that lets Microsoft tell the server about a change.
    -- The secret comes back with each message. Empty: the server only asks.
    subscription_id          text        NOT NULL DEFAULT '',
    subscription_secret      text        NOT NULL DEFAULT '',
    subscription_expires_at  timestamptz,
    -- When the server last tried to make or renew the subscription.
    subscription_tried_at    timestamptz,
    -- updated_at of the shopping list at the end of the last look. A list
    -- with another updated_at has a change that the link did not see.
    list_seen_at             timestamptz,
    -- The last look, and the last look without a problem.
    checked_at               timestamptz,
    synced_at                timestamptz,
    -- How the last look ended. 'list_gone': the list is no longer in
    -- Microsoft To Do. 'failed': Microsoft or the server had an error, and
    -- detail says which. The link tries again.
    problem                  text        NOT NULL DEFAULT '' CHECK (problem IN ('', 'list_gone', 'failed')),
    detail                   text        NOT NULL DEFAULT '',
    created_at               timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (list_id, group_id) REFERENCES shopping_lists (id, group_id) ON DELETE CASCADE,
    FOREIGN KEY (account_id, household_id) REFERENCES todo_accounts (id, household_id) ON DELETE CASCADE,
    -- A list of Microsoft To Do has one link.
    UNIQUE (account_id, todo_list_id)
);
CREATE INDEX todo_links_household_idx ON todo_links (household_id);
CREATE INDEX todo_links_subscription_idx ON todo_links (subscription_id) WHERE subscription_id <> '';

-- An item and a task that belong together, as the two were after the last
-- look. So the link knows on which side a person made a change.
CREATE TABLE todo_pairs (
    link_id    uuid    NOT NULL REFERENCES todo_links (id) ON DELETE CASCADE,
    task_id    text    NOT NULL,
    -- Null: the task became one with another item of the shopping list, and
    -- the link must take it off the list of Microsoft To Do. There is no
    -- foreign key: the link must see that an item is gone.
    item_id    uuid,
    item_text  text    NOT NULL DEFAULT '',
    task_text  text    NOT NULL DEFAULT '',
    done       boolean NOT NULL DEFAULT false,
    PRIMARY KEY (link_id, task_id)
);

-- +goose Down
DROP TABLE todo_pairs;
DROP TABLE todo_links;
DROP TABLE todo_accounts;
