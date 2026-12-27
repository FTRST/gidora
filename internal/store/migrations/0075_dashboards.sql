CREATE TABLE dashboards (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner       text NOT NULL REFERENCES users ON DELETE CASCADE,
    name        varchar(255) NOT NULL,
    description text NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX dashboards_owner_name ON dashboards (owner, lower(name));

-- Whom a dashboard is shared with: a project, a role in a project, a group, or
-- everyone signed in if all three are missing.
CREATE TABLE dashboard_shares (
    id           bigint GENERATED ALWAYS AS IDENTITY (START WITH 10000) PRIMARY KEY,
    dashboard_id bigint NOT NULL REFERENCES dashboards ON DELETE CASCADE,
    project_id   bigint REFERENCES projects ON DELETE CASCADE,
    role_id      bigint REFERENCES roles ON DELETE CASCADE,
    group_id     uuid REFERENCES groups ON DELETE CASCADE,
    CHECK (role_id IS NULL OR project_id IS NOT NULL),
    CHECK (group_id IS NULL OR project_id IS NULL),
    CONSTRAINT dashboard_shares_once UNIQUE NULLS NOT DISTINCT (dashboard_id, project_id, role_id, group_id)
);
CREATE INDEX dashboard_shares_project ON dashboard_shares (project_id) WHERE project_id IS NOT NULL;
CREATE INDEX dashboard_shares_role ON dashboard_shares (role_id) WHERE role_id IS NOT NULL;
CREATE INDEX dashboard_shares_group ON dashboard_shares (group_id) WHERE group_id IS NOT NULL;

-- A favourite stays when someone loses access, and only counts while they have it.
CREATE TABLE dashboard_favourites (
    dashboard_id bigint NOT NULL REFERENCES dashboards ON DELETE CASCADE,
    account_id   text NOT NULL REFERENCES users ON DELETE CASCADE,
    PRIMARY KEY (dashboard_id, account_id)
);
CREATE INDEX dashboard_favourites_account ON dashboard_favourites (account_id);

-- All questions about who sees a dashboard read this.
CREATE FUNCTION visible_dashboards(viewer text) RETURNS SETOF bigint
LANGUAGE sql STABLE AS $$
    SELECT d.id FROM dashboards d WHERE d.owner = viewer
    UNION
    SELECT s.dashboard_id
    FROM dashboard_shares s JOIN dashboards d ON d.id = s.dashboard_id JOIN users o ON o.account_id = d.owner
    WHERE o.active
      AND EXISTS (SELECT 1 FROM users v WHERE v.account_id = viewer AND v.active)
      AND (s.project_id IS NULL AND s.group_id IS NULL
        OR s.group_id IN (SELECT m.group_id FROM group_people m WHERE m.account_id = viewer)
        OR s.project_id IN (SELECT visible_projects(viewer))
          AND (s.role_id IS NULL OR (s.project_id, s.role_id) IN (
            SELECT r.project_id, r.role_id FROM project_roles r WHERE r.account_id = viewer)))
$$;

CREATE TABLE dashboard_gadgets (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    dashboard_id bigint NOT NULL REFERENCES dashboards ON DELETE CASCADE,
    module_key   text NOT NULL,
    title        varchar(255) NOT NULL,
    color        text NOT NULL,
    col          integer NOT NULL CHECK (col BETWEEN 0 AND 2),
    pos          integer NOT NULL CHECK (pos >= 0),
    UNIQUE (dashboard_id, col, pos) DEFERRABLE INITIALLY DEFERRED
);

CREATE TABLE dashboard_properties (
    gadget_id bigint NOT NULL REFERENCES dashboard_gadgets ON DELETE CASCADE,
    key       text NOT NULL CHECK (octet_length(key) BETWEEN 1 AND 255),
    value     json NOT NULL CHECK (octet_length(value::text) <= 32768),
    PRIMARY KEY (gadget_id, key)
);
