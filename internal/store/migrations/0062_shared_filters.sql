-- Whom a filter is shared with: a project, a role in a project, a group, or
-- everyone signed in if all three are missing.
CREATE TABLE filter_shares (
    id         bigint GENERATED ALWAYS AS IDENTITY (START WITH 10000) PRIMARY KEY,
    filter_id  bigint NOT NULL REFERENCES filters ON DELETE CASCADE,
    project_id bigint REFERENCES projects ON DELETE CASCADE,
    role_id    bigint REFERENCES roles ON DELETE CASCADE,
    group_id   uuid REFERENCES groups ON DELETE CASCADE,
    CHECK (role_id IS NULL OR project_id IS NOT NULL),
    CHECK (group_id IS NULL OR project_id IS NULL),
    CONSTRAINT filter_shares_once UNIQUE NULLS NOT DISTINCT (filter_id, project_id, role_id, group_id)
);
CREATE INDEX filter_shares_project ON filter_shares (project_id) WHERE project_id IS NOT NULL;
CREATE INDEX filter_shares_role ON filter_shares (role_id) WHERE role_id IS NOT NULL;
CREATE INDEX filter_shares_group ON filter_shares (group_id) WHERE group_id IS NOT NULL;

-- A favourite stays when someone loses access, and only counts while they have it.
CREATE TABLE filter_favourites (
    filter_id  bigint NOT NULL REFERENCES filters ON DELETE CASCADE,
    account_id text NOT NULL REFERENCES users ON DELETE CASCADE,
    PRIMARY KEY (filter_id, account_id)
);
CREATE INDEX filter_favourites_account ON filter_favourites (account_id);
INSERT INTO filter_favourites SELECT id, owner FROM filters WHERE favourite;
ALTER TABLE filters DROP COLUMN favourite;

-- Whether filters that this person makes through the API start shared with everyone.
ALTER TABLE users ADD COLUMN share_filters boolean NOT NULL DEFAULT false;

-- One row: the usual columns of search results. NULL until someone chooses.
CREATE TABLE search_columns (
    one     boolean PRIMARY KEY DEFAULT true CHECK (one),
    columns text[]
);
INSERT INTO search_columns DEFAULT VALUES;

-- All questions about who sees a filter read this.
CREATE FUNCTION visible_filters(viewer text) RETURNS SETOF bigint
LANGUAGE sql STABLE AS $$
    SELECT f.id FROM filters f WHERE f.owner = viewer
    UNION
    SELECT s.filter_id
    FROM filter_shares s JOIN filters f ON f.id = s.filter_id JOIN users o ON o.account_id = f.owner
    WHERE o.active
      AND EXISTS (SELECT 1 FROM users v WHERE v.account_id = viewer AND v.active)
      AND (s.project_id IS NULL AND s.group_id IS NULL
        OR s.group_id IN (SELECT m.group_id FROM group_people m WHERE m.account_id = viewer)
        OR s.project_id IN (SELECT visible_projects(viewer))
          AND (s.role_id IS NULL OR (s.project_id, s.role_id) IN (
            SELECT r.project_id, r.role_id FROM project_roles r WHERE r.account_id = viewer)))
$$;
