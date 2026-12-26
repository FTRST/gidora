CREATE TABLE oidc_links (
    issuer     text NOT NULL,
    subject    text NOT NULL,
    account_id text NOT NULL UNIQUE REFERENCES users ON DELETE CASCADE,
    PRIMARY KEY (issuer, subject)
);

CREATE TABLE oidc_attempts (
    cookie_hash bytea PRIMARY KEY,
    expires_at  timestamptz NOT NULL
);
CREATE INDEX oidc_attempts_expires_at ON oidc_attempts (expires_at);
