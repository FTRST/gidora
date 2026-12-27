CREATE TABLE oauth_apps (
    id text PRIMARY KEY DEFAULT gen_random_uuid()::text,
    name text NOT NULL,
    description text NOT NULL,
    redirects text[] NOT NULL,
    scopes text[] NOT NULL,
    active boolean NOT NULL,
    secret_hash bytea,
    revision text NOT NULL DEFAULT gen_random_uuid()::text
);

SELECT audit_table('settings','oauth_apps','id','name','active scopes','secret_hash redirects description');

CREATE TABLE oauth_grants (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    client text NOT NULL REFERENCES oauth_apps ON DELETE CASCADE,
    account_id text NOT NULL REFERENCES users ON DELETE CASCADE,
    scopes text[] NOT NULL,
    last_used timestamptz,
    touched timestamptz NOT NULL DEFAULT now(),
    UNIQUE (account_id, client)
);
CREATE INDEX oauth_by_client ON oauth_grants(client);

CREATE TABLE oauth_tokens (
    digest bytea PRIMARY KEY,
    grant_id bigint NOT NULL REFERENCES oauth_grants ON DELETE CASCADE,
    kind text NOT NULL,
    scopes text[] NOT NULL,
    redirect text NOT NULL DEFAULT '',
    challenge text NOT NULL DEFAULT '',
    expires timestamptz,
    spent timestamptz
);
CREATE INDEX oauth_by_grant ON oauth_tokens(grant_id);

CREATE FUNCTION expire_oauth() RETURNS void LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM oauth_grants WHERE touched <= now() - interval '90 days';
    DELETE FROM oauth_tokens WHERE expires <= now() AND spent IS NULL;
END;
$$;
