-- The one rule for who can see a person: themselves, administrators, and people
-- who are members of the same project. Every query that lists people or looks
-- one up must use it: WHERE account_id IN (SELECT visible_users($1)).
CREATE FUNCTION visible_users(viewer text) RETURNS SETOF text
LANGUAGE sql STABLE AS $$
    SELECT u.account_id
    FROM users u
    WHERE u.account_id = viewer
       OR EXISTS (SELECT 1 FROM users v WHERE v.account_id = viewer AND v.active AND v.administrator)
       OR EXISTS (SELECT 1
                  FROM project_members mine
                  JOIN project_members theirs USING (project_id)
                  JOIN projects p ON p.id = mine.project_id
                  WHERE mine.account_id = viewer AND theirs.account_id = u.account_id AND p.deleted_at IS NULL)
$$;

-- The one rule for who can get the issues of a project. It doesn't check who
-- may see the project.
CREATE FUNCTION assignable_users(project bigint) RETURNS SETOF text
LANGUAGE sql STABLE AS $$
    SELECT u.account_id
    FROM users u JOIN project_members m USING (account_id)
    WHERE m.project_id = project AND u.active
$$;
