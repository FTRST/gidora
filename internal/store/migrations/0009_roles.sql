ALTER TABLE project_members ADD COLUMN role text NOT NULL DEFAULT 'Member'
    CHECK (role IN ('Administrator', 'Member', 'Viewer'));

INSERT INTO project_members (project_id, account_id, role)
SELECT id, lead_account_id, 'Administrator' FROM projects
ON CONFLICT (project_id, account_id) DO UPDATE SET role = excluded.role;

CREATE OR REPLACE FUNCTION assignable_users(project bigint) RETURNS SETOF text
LANGUAGE sql STABLE AS $$
    SELECT u.account_id
    FROM users u JOIN project_members m USING (account_id)
    WHERE m.project_id = project AND u.active AND m.role <> 'Viewer'
$$;

CREATE FUNCTION project_role(viewer text, project bigint) RETURNS text
LANGUAGE sql STABLE AS $$
    SELECT CASE WHEN u.administrator THEN 'Administrator' ELSE m.role END
    FROM users u LEFT JOIN project_members m ON m.account_id = u.account_id AND m.project_id = project
    WHERE u.account_id = viewer AND u.active AND project IN (SELECT visible_projects(viewer))
$$;

ALTER TABLE users ADD COLUMN reset_hash bytea UNIQUE, ADD COLUMN reset_until timestamptz;
