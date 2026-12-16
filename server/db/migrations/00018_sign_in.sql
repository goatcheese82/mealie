-- +goose Up

-- A person can come from a reverse proxy that signed them in.
ALTER TABLE users DROP CONSTRAINT users_auth_method_check;
ALTER TABLE users ADD CONSTRAINT users_auth_method_check CHECK (auth_method IN ('password', 'ldap', 'oidc', 'proxy'));

-- An OpenID Connect sign-in that started and waits for the provider. The
-- browser keeps the state in a cookie; the row keeps what checks the answer.
CREATE TABLE oidc_sign_ins (
    state_hash   bytea       PRIMARY KEY,
    nonce        text        NOT NULL,
    verifier     text        NOT NULL,
    redirect_to  text        NOT NULL,
    expires_at   timestamptz NOT NULL
);

-- +goose Down
DROP TABLE oidc_sign_ins;
UPDATE users SET auth_method = 'password' WHERE auth_method = 'proxy';
ALTER TABLE users DROP CONSTRAINT users_auth_method_check;
ALTER TABLE users ADD CONSTRAINT users_auth_method_check CHECK (auth_method IN ('password', 'ldap', 'oidc'));
