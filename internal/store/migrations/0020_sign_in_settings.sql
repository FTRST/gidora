-- One row: how people may sign in, and who gets an account by doing so.
CREATE TABLE sign_in_settings (
    one             boolean PRIMARY KEY DEFAULT true CHECK (one),
    passwords       boolean NOT NULL DEFAULT true,
    account_domains text[] NOT NULL DEFAULT '{}'
);
INSERT INTO sign_in_settings DEFAULT VALUES;

-- The provider that the session came from. NULL after signing in with a password.
ALTER TABLE sessions ADD COLUMN issuer text;
