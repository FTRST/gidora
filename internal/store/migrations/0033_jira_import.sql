CREATE TABLE jira_imports (
    site text NOT NULL,
    jira_id text NOT NULL,
    project_id bigint UNIQUE NOT NULL REFERENCES projects ON DELETE CASCADE,
    state text NOT NULL DEFAULT 'running' CHECK (state IN ('running', 'done')),
    last_number integer NOT NULL DEFAULT 0,
    started_by text NOT NULL REFERENCES users,
    started_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    workflow_id uuid NOT NULL,
    workflow_version bigint NOT NULL DEFAULT 1,
    level_id bigint,
    accounts_created integer NOT NULL DEFAULT 0,
    PRIMARY KEY (site, jira_id)
);

CREATE TABLE jira_ids (
    site text NOT NULL,
    kind text NOT NULL,
    jira_id text NOT NULL,
    local_id text NOT NULL,
    -- NULL for people and statuses shared by the site.
    project_id bigint REFERENCES jira_imports(project_id) ON DELETE CASCADE,
    PRIMARY KEY (site, kind, jira_id)
);
CREATE INDEX jira_ids_project ON jira_ids(project_id);

CREATE TABLE jira_originals (
    issue_id bigint PRIMARY KEY REFERENCES issues ON DELETE CASCADE,
    data jsonb NOT NULL
);

-- Moving to the trash frees the key just like permanent deletion.
CREATE FUNCTION forget_jira_import() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM jira_imports WHERE project_id = NEW.id;
    RETURN NEW;
END;
$$;
CREATE TRIGGER trash_jira_import AFTER UPDATE OF deleted_at ON projects
    FOR EACH ROW WHEN (NEW.deleted_at IS NOT NULL) EXECUTE FUNCTION forget_jira_import();

-- Both visible_projects and project_viewers grant server administrators
-- access separately. No scheme may grant access until the last commit.
ALTER VIEW project_permissions RENAME TO scheme_permissions;
CREATE VIEW project_permissions AS
    SELECT g.* FROM scheme_permissions g
    WHERE NOT EXISTS (SELECT FROM jira_imports j WHERE j.project_id=g.project_id AND j.state='running');
