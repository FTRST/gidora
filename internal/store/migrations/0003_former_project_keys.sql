-- Keys that projects had before, so old links keep working. Nobody else can
-- take one while its project exists. Moving a project to the trash frees them.
CREATE TABLE former_project_keys (
    key        text PRIMARY KEY,
    project_id bigint NOT NULL REFERENCES projects ON DELETE CASCADE
);
CREATE INDEX former_project_keys_project_id ON former_project_keys (project_id);

-- The project that has this key, or had it. It doesn't check who may see it.
CREATE FUNCTION project_with_key(wanted text) RETURNS bigint
LANGUAGE sql STABLE AS $$
    SELECT coalesce(
        (SELECT id FROM projects WHERE key = wanted AND deleted_at IS NULL),
        (SELECT project_id FROM former_project_keys WHERE key = wanted))
$$;
