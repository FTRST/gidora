-- The token with which a sign-in provider may manage accounts (SCIM), only as a
-- hash. After replacing it, the former one can work until old_until.
CREATE TABLE scim_access (
    provider   text PRIMARY KEY,
    token_hash bytea NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    old_hash   bytea,
    old_until  timestamptz,
    called_at  timestamptz,
    problem    text,
    problem_at timestamptz
);

-- The accounts that a provider manages, with what it said about them.
CREATE TABLE scim_users (
    account_id     text PRIMARY KEY REFERENCES users ON DELETE CASCADE,
    provider       text NOT NULL,
    user_name      text NOT NULL,
    external_id    text,
    display_name   text NOT NULL DEFAULT '',
    formatted_name text NOT NULL DEFAULT '',
    given_name     text NOT NULL DEFAULT '',
    family_name    text NOT NULL DEFAULT '',
    email_type     text, -- NULL if the address is the user name
    active         boolean NOT NULL DEFAULT true,
    blocked        boolean NOT NULL DEFAULT false, -- deactivated by an administrator here
    deleted        boolean NOT NULL DEFAULT false, -- the provider doesn't see it any more
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX scim_users_name ON scim_users (provider, lower(user_name)) WHERE NOT deleted;
CREATE UNIQUE INDEX scim_users_external ON scim_users (provider, external_id) WHERE NOT deleted;

-- The provider's own groups. provider_groups says which groups here they fill.
CREATE TABLE scim_groups (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    provider    text NOT NULL,
    name        text NOT NULL,
    external_id text,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX scim_groups_name ON scim_groups (provider, name);
CREATE UNIQUE INDEX scim_groups_external ON scim_groups (provider, external_id);

CREATE TABLE scim_group_members (
    group_id   uuid NOT NULL REFERENCES scim_groups ON DELETE CASCADE,
    account_id text NOT NULL REFERENCES scim_users ON DELETE CASCADE,
    PRIMARY KEY (group_id, account_id)
);
CREATE INDEX scim_group_members_account ON scim_group_members (account_id);

-- Where the deciding provider's groups come from: its ID tokens or SCIM.
ALTER TABLE sign_in_settings ADD COLUMN groups_source text NOT NULL DEFAULT 'signIn'
    CHECK (groups_source IN ('signIn', 'scim'));
