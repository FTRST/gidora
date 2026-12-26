-- Two groups are built in and their members follow from the accounts. Clients
-- store the IDs, so these never change.
CREATE TABLE groups (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name text NOT NULL CHECK (length(name) BETWEEN 1 AND 255),
    built_in text UNIQUE CHECK (built_in IN ('everyone', 'administrators'))
);
CREATE UNIQUE INDEX groups_name ON groups (lower(name));
INSERT INTO groups (id, name, built_in) VALUES
    ('b8b30fb4-69f9-4f8a-9425-ff97a5c96037', 'gidora-users', 'everyone'),
    ('15cb3cfd-5cbb-4ae0-ad4c-5920fad16c30', 'gidora-administrators', 'administrators');

CREATE TABLE group_members (
    group_id uuid NOT NULL REFERENCES groups ON DELETE CASCADE,
    account_id text NOT NULL REFERENCES users ON DELETE CASCADE,
    PRIMARY KEY (group_id, account_id)
);
CREATE INDEX group_members_account ON group_members (account_id);

-- A group has one role in a project, like a person.
CREATE TABLE project_groups (
    project_id bigint NOT NULL REFERENCES projects ON DELETE CASCADE,
    group_id uuid NOT NULL REFERENCES groups ON DELETE CASCADE,
    role_id bigint NOT NULL DEFAULT default_role() REFERENCES roles ON DELETE SET DEFAULT,
    PRIMARY KEY (project_id, group_id)
);
CREATE INDEX project_groups_group ON project_groups (group_id);
CREATE INDEX project_groups_role ON project_groups (role_id);

-- Who is in which group. Nobody who is inactive is in one.
CREATE VIEW group_people AS
    SELECT m.group_id, m.account_id FROM group_members m JOIN users u USING (account_id) WHERE u.active
    UNION ALL
    SELECT g.id, u.account_id FROM groups g CROSS JOIN users u
    WHERE u.active AND (g.built_in = 'everyone' OR g.built_in = 'administrators' AND u.administrator);

-- Every role that someone has in a project, directly or through a group. All
-- questions about access must read this rather than project_members.
CREATE VIEW project_roles AS
    SELECT project_id, account_id, role_id FROM project_members
    UNION ALL
    SELECT g.project_id, p.account_id, g.role_id FROM project_groups g JOIN group_people p USING (group_id);

CREATE OR REPLACE FUNCTION visible_projects(viewer text) RETURNS SETOF bigint
LANGUAGE sql STABLE AS $$
    SELECT p.id
    FROM projects p
    WHERE p.deleted_at IS NULL
      AND (EXISTS (SELECT 1 FROM users u WHERE u.account_id = viewer AND u.active AND u.administrator)
        OR p.id IN (SELECT r.project_id FROM project_roles r WHERE r.account_id = viewer))
$$;

CREATE OR REPLACE FUNCTION visible_users(viewer text) RETURNS SETOF text
LANGUAGE sql STABLE AS $$
    SELECT u.account_id
    FROM users u
    WHERE u.account_id = viewer
       OR EXISTS (SELECT 1 FROM users v WHERE v.account_id = viewer AND v.active AND v.administrator)
       OR u.account_id IN (SELECT theirs.account_id
                           FROM project_roles mine
                           JOIN project_roles theirs USING (project_id)
                           JOIN projects p ON p.id = mine.project_id
                           WHERE mine.account_id = viewer AND p.deleted_at IS NULL)
$$;

CREATE OR REPLACE FUNCTION assignable_users(project bigint, viewer text) RETURNS SETOF text
LANGUAGE sql STABLE AS $$
    SELECT DISTINCT u.account_id
    FROM users u JOIN project_roles m USING (account_id)
    JOIN role_permissions g USING (role_id)
    WHERE m.project_id = project AND project IN (SELECT visible_projects(viewer))
      AND u.active AND g.permission = 'ASSIGNABLE_USER'
$$;
