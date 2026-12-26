CREATE TABLE users (
    account_id    text PRIMARY KEY DEFAULT gen_random_uuid()::text,
    email         text NOT NULL,
    display_name  text NOT NULL,
    password_hash text NOT NULL,
    administrator boolean NOT NULL DEFAULT false,
    active        boolean NOT NULL DEFAULT true,
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_email ON users (lower(email));

-- Sessions and tokens are stored as SHA-256 hashes, so a copy of the database
-- can't be used to sign in.
CREATE TABLE sessions (
    token_hash bytea PRIMARY KEY,
    account_id text NOT NULL REFERENCES users ON DELETE CASCADE,
    expires_at timestamptz NOT NULL
);
CREATE INDEX sessions_expires_at ON sessions (expires_at);

CREATE TABLE api_tokens (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    account_id   text NOT NULL REFERENCES users ON DELETE CASCADE,
    name         text NOT NULL,
    token_hash   bytea NOT NULL UNIQUE,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz
);
CREATE INDEX api_tokens_account_id ON api_tokens (account_id);

CREATE TABLE projects (
    id              bigint GENERATED ALWAYS AS IDENTITY (START WITH 10000) PRIMARY KEY,
    key             text NOT NULL,
    name            text NOT NULL,
    description     text NOT NULL DEFAULT '',
    url             text NOT NULL DEFAULT '',
    lead_account_id text NOT NULL REFERENCES users,
    created_at      timestamptz NOT NULL DEFAULT now(),
    deleted_at      timestamptz -- set while the project is in the trash
);
CREATE UNIQUE INDEX projects_key ON projects (key) WHERE deleted_at IS NULL;

CREATE TABLE project_members (
    project_id bigint NOT NULL REFERENCES projects ON DELETE CASCADE,
    account_id text NOT NULL REFERENCES users ON DELETE CASCADE,
    PRIMARY KEY (project_id, account_id)
);
CREATE INDEX project_members_account_id ON project_members (account_id);

-- The one rule for who can see a project. Every query that returns something
-- from a project must use it: WHERE project_id IN (SELECT visible_projects($1)).
CREATE FUNCTION visible_projects(viewer text) RETURNS SETOF bigint
LANGUAGE sql STABLE AS $$
    SELECT p.id
    FROM projects p
    WHERE p.deleted_at IS NULL
      AND (EXISTS (SELECT 1 FROM users u WHERE u.account_id = viewer AND u.active AND u.administrator)
        OR EXISTS (SELECT 1 FROM project_members m WHERE m.project_id = p.id AND m.account_id = viewer))
$$;
