CREATE TABLE field_schemes (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL,
    description text NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX field_scheme_names ON field_schemes (lower(name));
INSERT INTO field_schemes(name) VALUES ('Default');

-- No row means the existing general and project contexts apply.
CREATE TABLE field_scheme_projects (
    project_id bigint PRIMARY KEY REFERENCES projects ON DELETE CASCADE,
    scheme_id bigint NOT NULL REFERENCES field_schemes CHECK (scheme_id > 1)
);
CREATE INDEX field_scheme_members ON field_scheme_projects (scheme_id);

-- Only a former general context may be shared again. A local context
-- can have no projects after its last project was permanently deleted.
ALTER TABLE field_contexts ADD COLUMN detached boolean NOT NULL DEFAULT false CHECK (NOT (detached AND all_projects));
CREATE UNIQUE INDEX field_contexts_detached ON field_contexts(field_id) WHERE detached;

CREATE TABLE field_scheme_items (
    scheme_id bigint REFERENCES field_schemes ON DELETE CASCADE CHECK (scheme_id > 1),
    field_id bigint REFERENCES custom_fields ON DELETE CASCADE,
    context_id bigint NOT NULL,
    type_ids integer[] NOT NULL DEFAULT '{}',
    PRIMARY KEY (scheme_id, field_id),
    FOREIGN KEY (field_id, context_id) REFERENCES field_contexts(field_id, id)
);
CREATE INDEX field_scheme_context ON field_scheme_items (context_id);

CREATE TABLE field_parameters (
    scheme_id bigint NOT NULL REFERENCES field_schemes ON DELETE CASCADE,
    field_id bigint NOT NULL REFERENCES custom_fields ON DELETE CASCADE,
    type_id integer REFERENCES issue_types ON DELETE CASCADE,
    required boolean,
    description text,
    UNIQUE NULLS NOT DISTINCT (scheme_id, field_id, type_id)
);

CREATE VIEW field_scopes AS
    SELECT 1::bigint AS scheme_id, field_id, id AS context_id, type_ids FROM field_contexts WHERE all_projects
    UNION ALL SELECT scheme_id, field_id, context_id, type_ids FROM field_scheme_items;

-- Pick the scope before looking at the issue type. In particular an absent
-- field in an explicit list must never fall back to the general context.
CREATE FUNCTION field_scope(field bigint, project bigint) RETURNS TABLE(id bigint, type_ids integer[])
LANGUAGE sql STABLE AS $$
    SELECT c.id, c.type_ids FROM field_contexts c
    WHERE c.field_id = field
      AND NOT EXISTS (SELECT FROM field_scheme_projects WHERE project_id = project)
      AND coalesce((SELECT o.context_id = c.id FROM field_context_projects o
                    WHERE o.field_id = field AND o.project_id = project), c.all_projects)
    UNION ALL
    SELECT i.context_id, i.type_ids FROM field_scheme_projects p
    JOIN field_scheme_items i USING (scheme_id)
    WHERE p.project_id = project AND i.field_id = field
$$;

CREATE OR REPLACE FUNCTION field_context(field bigint, project bigint, type integer) RETURNS SETOF bigint
LANGUAGE sql STABLE AS $$
    SELECT s.id FROM field_scope(field, project) s
    WHERE type IS NULL OR s.type_ids = '{}' OR type = ANY(s.type_ids)
$$;

CREATE OR REPLACE VIEW fields_everywhere AS
    WITH used AS (SELECT DISTINCT scheme_id FROM field_scheme_projects)
    SELECT field_id FROM field_contexts c GROUP BY field_id
    HAVING bool_or(all_projects) AND bool_and(type_ids = '{}')
       AND (SELECT count(*) FROM used) = (
           SELECT count(*) FROM field_scheme_items i JOIN used USING (scheme_id)
           WHERE i.field_id = c.field_id AND i.type_ids = '{}');

CREATE OR REPLACE FUNCTION visible_contexts(viewer text) RETURNS SETOF bigint
LANGUAGE sql STABLE AS $$
    SELECT id FROM field_contexts
    WHERE all_projects OR EXISTS (SELECT 1 FROM users WHERE account_id = viewer AND active AND administrator)
    UNION ALL
    SELECT context_id FROM field_context_projects WHERE project_id IN (SELECT visible_projects(viewer))
    UNION ALL
    SELECT i.context_id FROM field_scheme_items i JOIN field_scheme_projects p USING (scheme_id)
    WHERE p.project_id IN (SELECT visible_projects(viewer))
$$;

SELECT audit_table('fields','field_contexts','id','name','field_id all_projects type_ids detached','description default_value');
SELECT audit_table('fields','field_schemes','id','name','','description');
SELECT audit_table('fields','field_scheme_projects','project_id',NULL,'project_id scheme_id','','scheme_id');
SELECT audit_table('fields','field_scheme_items','scheme_id',NULL,'field_id context_id type_ids','','scheme_id');
SELECT audit_table('fields','field_parameters','scheme_id',NULL,'field_id type_id required','description','scheme_id');

CREATE FUNCTION project_field_lists(viewer text)
RETURNS TABLE(project_id bigint, scheme_id bigint, key text, name text)
LANGUAGE sql STABLE AS $$
    SELECT p.id, coalesce(a.scheme_id, CASE WHEN EXISTS (
        SELECT FROM field_context_projects c WHERE c.project_id=p.id
    ) THEN -p.id ELSE 1 END), p.key::text, p.name::text
    FROM projects p LEFT JOIN field_scheme_projects a ON a.project_id=p.id
    WHERE p.id IN (SELECT visible_projects(viewer))
$$;
