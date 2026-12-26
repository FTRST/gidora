CREATE TABLE screen_revision (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    version integer NOT NULL DEFAULT 1
);
INSERT INTO screen_revision DEFAULT VALUES;

CREATE TABLE screens (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL,
    fields jsonb NOT NULL
);
CREATE UNIQUE INDEX screen_names ON screens (lower(name));

INSERT INTO screens (name, fields)
SELECT 'Default', jsonb_agg(jsonb_build_object(
    'key', key, 'create', true, 'edit', true, 'page', true, 'required', false
) ORDER BY position)
FROM (
    SELECT key, position FROM unnest(ARRAY['description','assignee','priority','labels','duedate','reporter'])
        WITH ORDINALITY AS builtins(key, position)
    UNION ALL
    SELECT 'customfield_' || id, 6 + id FROM custom_fields
) AS initial;

CREATE TABLE screen_assignments (
    project_id bigint REFERENCES projects ON DELETE CASCADE,
    type_id text NOT NULL,
    screen_id bigint NOT NULL REFERENCES screens ON DELETE CASCADE,
    PRIMARY KEY (project_id, type_id)
);
