CREATE TABLE security_schemes (
    id bigint GENERATED ALWAYS AS IDENTITY (START WITH 10000) PRIMARY KEY,
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    version bigint NOT NULL DEFAULT 1
);
CREATE UNIQUE INDEX security_scheme_name ON security_schemes (lower(name));

CREATE TABLE security_levels (
    id bigint GENERATED ALWAYS AS IDENTITY (START WITH 10000) PRIMARY KEY,
    scheme_id bigint NOT NULL REFERENCES security_schemes ON DELETE CASCADE,
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    is_default boolean NOT NULL DEFAULT false
);
CREATE INDEX security_levels_scheme ON security_levels (scheme_id);
CREATE UNIQUE INDEX security_default ON security_levels (scheme_id) WHERE is_default;

CREATE TABLE security_members (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    level_id bigint NOT NULL REFERENCES security_levels ON DELETE CASCADE,
    holder text NOT NULL CHECK (holder IN ('projectRole','group','user','projectLead','reporter','assignee')),
    role_id bigint REFERENCES roles ON DELETE CASCADE,
    group_id uuid REFERENCES groups ON DELETE CASCADE,
    account_id text,
    CHECK ((holder = 'projectRole') = (role_id IS NOT NULL)),
    CHECK ((holder = 'group') = (group_id IS NOT NULL)),
    CHECK ((holder = 'user') = (account_id IS NOT NULL)),
    UNIQUE NULLS NOT DISTINCT (level_id, holder, role_id, group_id, account_id)
);
CREATE INDEX security_roles ON security_members (role_id) WHERE role_id IS NOT NULL;
CREATE INDEX security_groups ON security_members (group_id) WHERE group_id IS NOT NULL;
CREATE INDEX security_accounts ON security_members (account_id) WHERE account_id IS NOT NULL;

ALTER TABLE projects ADD COLUMN security_scheme_id bigint REFERENCES security_schemes ON DELETE SET NULL;
CREATE INDEX projects_security ON projects (security_scheme_id);
-- Only projects in the trash can still refer to a deleted scheme.
ALTER TABLE issues ADD COLUMN level_id bigint REFERENCES security_levels ON DELETE SET NULL;
CREATE INDEX issues_level ON issues (level_id) WHERE level_id IS NOT NULL;

INSERT INTO permission_grants (scheme_id, permission, holder, role_id)
SELECT id, 'SET_ISSUE_SECURITY', 'projectRole', 1 FROM permission_schemes;

CREATE FUNCTION open_levels(viewer text) RETURNS TABLE(project_id bigint, level_id bigint)
LANGUAGE sql STABLE AS $$
    SELECT p.id, l.id FROM projects p JOIN security_levels l ON l.scheme_id = p.security_scheme_id
    JOIN security_members m ON m.level_id = l.id
    WHERE p.id IN (SELECT visible_projects(viewer)) AND (
        m.account_id = viewer OR m.holder = 'projectLead' AND p.lead_account_id = viewer
        OR m.group_id IN (SELECT g.group_id FROM group_people g WHERE g.account_id = viewer)
        OR (p.id, m.role_id) IN (SELECT r.project_id, r.role_id FROM project_roles r WHERE r.account_id = viewer)
    )
$$;

CREATE OR REPLACE FUNCTION watcher_ids(issue bigint, project bigint) RETURNS text[]
LANGUAGE sql STABLE AS $$
    SELECT array_agg(w.account_id ORDER BY w.account_id)
    FROM issue_watchers w JOIN users u USING (account_id) JOIN issues i ON i.id = w.issue_id
    WHERE w.issue_id = issue AND w.watching AND u.active AND i.project_id = project
      AND (i.project_id IN (SELECT visible_projects(w.account_id))
      AND (i.level_id IS NULL OR EXISTS (SELECT 1 FROM users admin WHERE admin.account_id = w.account_id AND admin.active AND admin.administrator)
        OR (i.project_id, i.level_id) IN (SELECT * FROM open_levels(w.account_id))
        OR i.reporter_account_id = w.account_id AND i.level_id IN (SELECT level_id FROM security_members WHERE holder = 'reporter')
        OR i.assignee_account_id IS NOT NULL AND i.assignee_account_id = w.account_id AND i.level_id IN (SELECT level_id FROM security_members WHERE holder = 'assignee')))
$$;
