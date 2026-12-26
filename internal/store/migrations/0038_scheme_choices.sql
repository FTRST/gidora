CREATE TABLE permission_default (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    scheme_id bigint NOT NULL REFERENCES permission_schemes
);
INSERT INTO permission_default (scheme_id) VALUES (1);

CREATE FUNCTION keep_permission_default() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'Choose another default permission scheme instead';
END;
$$;
CREATE TRIGGER keep_permission_default BEFORE DELETE OR TRUNCATE ON permission_default
    FOR EACH STATEMENT EXECUTE FUNCTION keep_permission_default();

CREATE FUNCTION default_permission_scheme() RETURNS bigint LANGUAGE sql STABLE AS $$
    SELECT scheme_id FROM permission_default
$$;

ALTER TABLE projects
    DROP CONSTRAINT projects_permission_scheme_id_fkey,
    ALTER COLUMN permission_scheme_id SET DEFAULT default_permission_scheme(),
    ADD FOREIGN KEY (permission_scheme_id) REFERENCES permission_schemes;

-- A paused import used to require scheme 1. Keep that check across the upgrade.
ALTER TABLE jira_imports ADD COLUMN permission_scheme_id bigint NOT NULL DEFAULT 1;
ALTER TABLE jira_imports ALTER COLUMN permission_scheme_id DROP DEFAULT;

ALTER TABLE permission_grants
    ADD COLUMN field_id bigint REFERENCES custom_fields ON DELETE CASCADE,
    DROP CONSTRAINT permission_grants_holder_check,
    ADD CHECK (holder IN ('projectRole','group','user','projectLead','reporter','assignee','userCustomField')),
    ADD CHECK ((holder = 'userCustomField') = (field_id IS NOT NULL)),
    DROP CONSTRAINT permission_grants_once,
    ADD CONSTRAINT permission_grants_once UNIQUE NULLS NOT DISTINCT
        (scheme_id, permission, holder, role_id, group_id, account_id, field_id);
CREATE INDEX permission_grants_field ON permission_grants (field_id) WHERE field_id IS NOT NULL;
CREATE INDEX custom_issue_person ON custom_values (issue_id, field_id, account_id) WHERE account_id IS NOT NULL;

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
    WHERE v.account_id IS NOT NULL;
