-- Parts of a project. An issue can have several.
CREATE TABLE components (
    id bigint GENERATED ALWAYS AS IDENTITY (START WITH 10000) PRIMARY KEY,
    project_id bigint NOT NULL REFERENCES projects ON DELETE CASCADE,
    name text NOT NULL CHECK (name <> ''),
    description text NOT NULL DEFAULT '',
    lead_account_id text REFERENCES users,
    assignee_type text NOT NULL DEFAULT 'PROJECT_DEFAULT'
        CHECK (assignee_type IN ('PROJECT_DEFAULT', 'COMPONENT_LEAD', 'PROJECT_LEAD', 'UNASSIGNED'))
);
CREATE UNIQUE INDEX components_name ON components (project_id, lower(name));

CREATE TABLE issue_components (
    issue_id bigint NOT NULL REFERENCES issues ON DELETE CASCADE,
    component_id bigint NOT NULL REFERENCES components ON DELETE CASCADE,
    PRIMARY KEY (issue_id, component_id)
);
CREATE INDEX issue_components_component ON issue_components (component_id);

-- The default screen shows them after the labels, or last. Projects without
-- components don't have the field.
UPDATE screens s SET fields = (
    SELECT jsonb_agg(item ORDER BY place)
    FROM (
        SELECT item, place::numeric FROM jsonb_array_elements(s.fields) WITH ORDINALITY AS f(item, place)
        UNION ALL
        SELECT '{"key": "components", "create": true, "edit": true, "page": true, "required": false}',
               coalesce((SELECT place FROM jsonb_array_elements(s.fields) WITH ORDINALITY AS f(item, place) WHERE item->>'key' = 'labels'),
                        jsonb_array_length(s.fields)) + 0.5
    ) AS items(item, place))
WHERE s.id = 1;
