-- What a project ships. Issues name the versions that they affect and those that fix them.
CREATE TABLE versions (
    id bigint GENERATED ALWAYS AS IDENTITY (START WITH 10000) PRIMARY KEY,
    project_id bigint NOT NULL REFERENCES projects ON DELETE CASCADE,
    name text NOT NULL CHECK (name <> ''),
    description text NOT NULL DEFAULT '',
    start_date date,
    release_date date,
    released boolean NOT NULL DEFAULT false,
    archived boolean NOT NULL DEFAULT false,
    -- The order in the project, from the earliest to the latest.
    position bigint NOT NULL,
    CHECK (start_date <= release_date)
);
CREATE UNIQUE INDEX versions_name ON versions (project_id, lower(name));

CREATE TABLE issue_versions (
    issue_id bigint NOT NULL REFERENCES issues ON DELETE CASCADE,
    version_id bigint NOT NULL REFERENCES versions ON DELETE CASCADE,
    -- The version fixes the issue. Otherwise the issue affects the version.
    fixes boolean NOT NULL,
    PRIMARY KEY (issue_id, fixes, version_id)
);
CREATE INDEX issue_versions_version ON issue_versions (version_id, fixes);

-- The default screen shows them after the components, or last. Projects without
-- versions don't have the fields.
UPDATE screens s SET fields = (
    SELECT jsonb_agg(item ORDER BY place)
    FROM (
        SELECT item, place::numeric FROM jsonb_array_elements(s.fields) WITH ORDINALITY AS f(item, place)
        UNION ALL
        SELECT jsonb_build_object('key', key, 'create', true, 'edit', true, 'page', true, 'required', false),
               coalesce((SELECT place FROM jsonb_array_elements(s.fields) WITH ORDINALITY AS f(item, place) WHERE item->>'key' = 'components'),
                        jsonb_array_length(s.fields)) + part
        FROM (VALUES ('versions', 0.3), ('fixVersions', 0.6)) AS fresh(key, part)
    ) AS items(item, place))
WHERE s.id = 1;
