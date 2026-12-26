-- An account can have a link to each provider, but only one.
ALTER TABLE oidc_links DROP CONSTRAINT oidc_links_account_id_key;
ALTER TABLE oidc_links ADD UNIQUE (account_id, issuer);

-- The session of someone who is adding a link. NULL for a sign-in. The attempt
-- goes with the session.
ALTER TABLE oidc_attempts ADD COLUMN session_hash bytea REFERENCES sessions ON DELETE CASCADE;

-- Which providers are trusted with addresses in which email domains. "main" is
-- the provider that a server already had.
CREATE TABLE account_domains (
    domain   text NOT NULL,
    provider text NOT NULL,
    PRIMARY KEY (domain, provider)
);
INSERT INTO account_domains SELECT DISTINCT unnest(account_domains), 'main' FROM sign_in_settings;
ALTER TABLE sign_in_settings DROP COLUMN account_domains;

-- The one provider that decides about groups and administrators.
ALTER TABLE sign_in_settings ADD COLUMN groups_provider text NOT NULL DEFAULT 'main';
