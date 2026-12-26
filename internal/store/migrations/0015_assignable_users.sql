-- The caller supplies the roles that grant ASSIGNABLE_USER.
DROP FUNCTION assignable_users(bigint);

CREATE FUNCTION assignable_users(project bigint, roles text[], viewer text) RETURNS SETOF text
LANGUAGE sql STABLE AS $$
    SELECT u.account_id
    FROM users u JOIN project_members m USING (account_id)
    WHERE m.project_id = project AND project IN (SELECT visible_projects(viewer))
      AND u.active AND m.role = ANY(roles)
$$;
