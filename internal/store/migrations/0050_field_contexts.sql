-- The choices and the default value of a field in some or all projects. Each field
-- keeps the one it had, under its own ID, so both take their IDs from one sequence.
CREATE TABLE field_contexts (
    id            bigint DEFAULT nextval('custom_fields_id_seq') PRIMARY KEY,
    field_id      bigint NOT NULL REFERENCES custom_fields ON DELETE CASCADE,
    name          text CHECK (length(name) BETWEEN 1 AND 255), -- none for the name of the field
    description   text,
    -- Not the same as having no projects: the only one may have been deleted for good.
    all_projects  boolean NOT NULL,
    type_ids      integer[] NOT NULL DEFAULT '{}', -- empty for all types
    default_value text, -- as in actions of workflows
    UNIQUE (field_id, id)
);
CREATE UNIQUE INDEX field_contexts_general ON field_contexts (field_id) WHERE all_projects;

CREATE TABLE field_context_projects (
    field_id   bigint NOT NULL,
    project_id bigint NOT NULL REFERENCES projects ON DELETE CASCADE,
    context_id bigint NOT NULL,
    PRIMARY KEY (field_id, project_id),
    FOREIGN KEY (field_id, context_id) REFERENCES field_contexts (field_id, id) ON DELETE CASCADE
);
CREATE INDEX field_context_projects_project ON field_context_projects (project_id);
CREATE INDEX field_context_projects_context ON field_context_projects (context_id);

INSERT INTO field_contexts (id, field_id, all_projects) SELECT id, id, true FROM custom_fields;

-- A choice that issues still have when its context is deleted belongs to none.
ALTER TABLE custom_options ADD COLUMN context_id bigint;
UPDATE custom_options SET context_id = field_id;
ALTER TABLE custom_options
    DROP CONSTRAINT custom_options_field_id_folded_key,
    ADD UNIQUE (context_id, folded) DEFERRABLE INITIALLY IMMEDIATE,
    ADD FOREIGN KEY (field_id, context_id) REFERENCES field_contexts (field_id, id) ON DELETE SET NULL (context_id);
CREATE INDEX custom_options_name ON custom_options (field_id, folded);

-- The context that counts for a field in a project, or nothing if the field doesn't
-- exist there. A project's own context wins, also when it leaves out the type.
-- Without a type, any will do.
CREATE FUNCTION field_context(field bigint, project bigint, type integer) RETURNS SETOF bigint
LANGUAGE sql STABLE AS $$
    SELECT c.id FROM field_contexts c
    WHERE c.field_id = field
      AND (type IS NULL OR c.type_ids = '{}' OR type = ANY(c.type_ids))
      AND coalesce((SELECT o.context_id = c.id FROM field_context_projects o
                    WHERE o.field_id = field AND o.project_id = project), c.all_projects)
$$;

-- Fields that exist in every project and for every type, as most do.
CREATE VIEW fields_everywhere AS
    SELECT field_id FROM field_contexts GROUP BY field_id
    HAVING bool_or(all_projects) AND bool_and(type_ids = '{}');

-- The contexts whose choices someone may know.
CREATE FUNCTION visible_contexts(viewer text) RETURNS SETOF bigint
LANGUAGE sql STABLE AS $$
    SELECT id FROM field_contexts
    WHERE all_projects OR EXISTS (SELECT 1 FROM users WHERE account_id = viewer AND active AND administrator)
    UNION ALL
    SELECT context_id FROM field_context_projects WHERE project_id IN (SELECT visible_projects(viewer))
$$;

-- A person in a field that doesn't exist for the issue gets nothing from it.
CREATE OR REPLACE VIEW issue_permissions AS
    SELECT i.id AS issue_id, i.project_id, i.reporter_account_id AS account_id, g.permission, g.holder
    FROM issues i JOIN projects p ON p.id = i.project_id
    JOIN permission_grants g ON g.scheme_id = p.permission_scheme_id AND g.holder = 'reporter'
    UNION ALL
    SELECT i.id, i.project_id, i.assignee_account_id, g.permission, g.holder
    FROM issues i JOIN projects p ON p.id = i.project_id
    JOIN permission_grants g ON g.scheme_id = p.permission_scheme_id AND g.holder = 'assignee'
    WHERE i.assignee_account_id IS NOT NULL
    UNION ALL
    SELECT i.id, i.project_id, v.account_id, g.permission, g.holder
    FROM issues i JOIN projects p ON p.id = i.project_id
    JOIN permission_grants g ON g.scheme_id = p.permission_scheme_id
    JOIN custom_fields f ON f.id = g.field_id AND NOT f.trashed
    JOIN custom_values v ON v.issue_id = i.id AND v.field_id = f.id
    WHERE v.account_id IS NOT NULL
      AND (f.id IN (SELECT field_id FROM fields_everywhere)
           OR EXISTS (SELECT 1 FROM field_context(f.id, i.project_id, i.type_id)));
