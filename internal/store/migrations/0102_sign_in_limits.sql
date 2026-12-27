-- How often someone tried a password lately. Keys are hashes, because people
-- also type a password where the address belongs. Losing it in a crash does no harm.
CREATE UNLOGGED TABLE sign_in_attempts (
    key bytea PRIMARY KEY,
    failures integer NOT NULL,
    since timestamptz NOT NULL
);
CREATE INDEX sign_in_attempts_since ON sign_in_attempts (since);

-- Browsers in which someone signed in with the right password. A stranger's
-- wrong guesses don't count for them.
CREATE TABLE known_browsers (
    account_id text NOT NULL REFERENCES users ON DELETE CASCADE,
    hash bytea NOT NULL,
    used timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (hash, account_id)
);
CREATE INDEX known_browsers_account ON known_browsers (account_id, used DESC);
