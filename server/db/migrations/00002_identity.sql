-- +goose Up
CREATE EXTENSION IF NOT EXISTS citext;

-- A group is one installation's top-level tenant. It holds households and
-- shares organizers (tags, categories, foods) between them.
CREATE TABLE groups (
    id          uuid        PRIMARY KEY DEFAULT uuidv7(),
    name        text        NOT NULL UNIQUE CHECK (length(trim(name)) > 0),
    slug        text        NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

-- A household owns recipes, meal plans and shopping lists.
CREATE TABLE households (
    id                 uuid        PRIMARY KEY DEFAULT uuidv7(),
    group_id           uuid        NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    name               text        NOT NULL CHECK (length(trim(name)) > 0),
    slug               text        NOT NULL CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    private            boolean     NOT NULL DEFAULT true,
    first_day_of_week  smallint    NOT NULL DEFAULT 0 CHECK (first_day_of_week BETWEEN 0 AND 6),
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    UNIQUE (group_id, slug),
    UNIQUE (group_id, name),
    -- Lets child tables reference (household, group) together, so a row can
    -- never point at a household from another group.
    UNIQUE (id, group_id)
);

CREATE TABLE users (
    id                    uuid        PRIMARY KEY DEFAULT uuidv7(),
    group_id              uuid        NOT NULL,
    household_id          uuid        NOT NULL,
    email                 citext      NOT NULL UNIQUE,
    username              citext      NOT NULL UNIQUE CHECK (username ~ '^[A-Za-z0-9._-]{2,64}$'),
    full_name             text        NOT NULL DEFAULT '',
    password_hash         text,
    auth_method           text        NOT NULL DEFAULT 'password' CHECK (auth_method IN ('password', 'ldap', 'oidc')),
    is_admin              boolean     NOT NULL DEFAULT false,
    can_manage_group      boolean     NOT NULL DEFAULT false,
    can_manage_household  boolean     NOT NULL DEFAULT false,
    can_invite            boolean     NOT NULL DEFAULT false,
    can_organize          boolean     NOT NULL DEFAULT false,
    failed_logins         integer     NOT NULL DEFAULT 0,
    locked_at             timestamptz,
    created_at            timestamptz NOT NULL DEFAULT now(),
    updated_at            timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (household_id, group_id) REFERENCES households (id, group_id) ON DELETE RESTRICT,
    FOREIGN KEY (group_id) REFERENCES groups (id) ON DELETE CASCADE
);
CREATE INDEX users_household_idx ON users (household_id);

-- Browser sessions. Only a SHA-256 hash of the cookie value is stored.
CREATE TABLE sessions (
    id            uuid        PRIMARY KEY DEFAULT uuidv7(),
    user_id       uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash    bytea       NOT NULL UNIQUE,
    expires_at    timestamptz NOT NULL,
    last_seen_at  timestamptz NOT NULL DEFAULT now(),
    user_agent    text        NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sessions_user_idx ON sessions (user_id);
CREATE INDEX sessions_expires_idx ON sessions (expires_at);

-- Long-lived API tokens for scripts and integrations.
CREATE TABLE api_tokens (
    id            uuid        PRIMARY KEY DEFAULT uuidv7(),
    user_id       uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name          text        NOT NULL CHECK (length(trim(name)) > 0),
    token_hash    bytea       NOT NULL UNIQUE,
    last_used_at  timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, name)
);

CREATE TABLE invites (
    id            uuid        PRIMARY KEY DEFAULT uuidv7(),
    group_id      uuid        NOT NULL,
    household_id  uuid        NOT NULL,
    token_hash    bytea       NOT NULL UNIQUE,
    uses_left     integer     NOT NULL CHECK (uses_left >= 0),
    email         citext,
    created_by    uuid        REFERENCES users (id) ON DELETE SET NULL,
    expires_at    timestamptz NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (household_id, group_id) REFERENCES households (id, group_id) ON DELETE CASCADE
);
CREATE INDEX invites_household_idx ON invites (household_id);

CREATE TABLE password_resets (
    id          uuid        PRIMARY KEY DEFAULT uuidv7(),
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash  bytea       NOT NULL UNIQUE,
    expires_at  timestamptz NOT NULL,
    used_at     timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE password_resets;
DROP TABLE invites;
DROP TABLE api_tokens;
DROP TABLE sessions;
DROP TABLE users;
DROP TABLE households;
DROP TABLE groups;
