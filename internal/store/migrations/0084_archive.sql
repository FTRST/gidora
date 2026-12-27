-- Whatever has a time here is put away and read-only.
ALTER TABLE issues ADD COLUMN archived_at timestamptz, ADD COLUMN archived_by text REFERENCES users;
ALTER TABLE projects ADD COLUMN archived_at timestamptz, ADD COLUMN archived_by text REFERENCES users;
CREATE INDEX issues_archived ON issues (project_id, archived_at DESC, id DESC) WHERE archived_at IS NOT NULL;

-- Nothing runs in an archived project. Schedules stay, and wait.
CREATE FUNCTION drop_rule_work() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM automation_events WHERE project_id = NEW.id;
    RETURN NEW;
END $$;
CREATE TRIGGER archive_rule_events AFTER UPDATE OF archived_at ON projects
    FOR EACH ROW WHEN (NEW.archived_at IS NOT NULL) EXECUTE FUNCTION drop_rule_work();
CREATE TRIGGER archive_rule_requests AFTER UPDATE OF archived_at ON projects
    FOR EACH ROW WHEN (NEW.archived_at IS NOT NULL) EXECUTE FUNCTION cancel_rule_requests();

-- The server refuses changes to archived issues with a check in package access. This
-- is for a write that forgets it. Upkeep by administrators says so for its transaction.
-- What other triggers and foreign keys do, such as deleting a project, is allowed.
CREATE FUNCTION refuse_archived(VARIADIC ids bigint[]) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
    IF pg_trigger_depth() > 1 OR current_setting('gidora.upkeep', true) = 'on' THEN
        RETURN;
    END IF;
    IF EXISTS (SELECT 1 FROM issues i JOIN projects p ON p.id = i.project_id
        WHERE i.id = ANY(ids) AND (i.archived_at IS NOT NULL OR p.archived_at IS NOT NULL)) THEN
        RAISE EXCEPTION 'the issue is archived' USING ERRCODE = 'GA001';
    END IF;
END $$;

CREATE FUNCTION keep_archived_issue() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        -- The project says no here, and the issue doesn't exist yet.
        IF EXISTS (SELECT 1 FROM projects WHERE id = NEW.project_id AND archived_at IS NOT NULL) THEN
            RAISE EXCEPTION 'the project is archived' USING ERRCODE = 'GA001';
        END IF;
        RETURN NEW;
    ELSIF TG_OP = 'DELETE' THEN
        PERFORM refuse_archived(OLD.id);
        RETURN OLD;
    ELSIF NEW.archived_at IS NOT NULL OR OLD.archived_at IS NULL THEN -- not while it comes back
        PERFORM refuse_archived(OLD.id);
    END IF;
    RETURN NEW;
END $$;
-- The order in the project, the time of the last change and the archive itself aren't content.
CREATE TRIGGER keep_archived_issue BEFORE INSERT OR DELETE OR UPDATE OF project_id, number, type_id, status_id,
    priority_id, summary, description, assignee_account_id, reporter_account_id, labels, due_date, in_backlog, sprint_id,
    level_id, parent_id, original_estimate, remaining_estimate ON issues
    FOR EACH ROW EXECUTE FUNCTION keep_archived_issue();

CREATE FUNCTION keep_archived_content() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        PERFORM refuse_archived(OLD.issue_id);
        RETURN OLD;
    END IF;
    PERFORM refuse_archived(NEW.issue_id);
    RETURN NEW;
END $$;
DO $$
DECLARE
    content text;
BEGIN
    FOREACH content IN ARRAY ARRAY['comments', 'worklogs', 'web_links', 'custom_values', 'issue_components',
        'issue_versions', 'issue_resolutions', 'issue_votes', 'issue_watchers'] LOOP
        EXECUTE format('CREATE TRIGGER keep_archived_content BEFORE INSERT OR UPDATE OR DELETE ON %I
            FOR EACH ROW EXECUTE FUNCTION keep_archived_content()', content);
    END LOOP;
END $$;
-- A file whose upload didn't end can always be cleared away.
CREATE TRIGGER keep_archived_content BEFORE INSERT OR UPDATE ON attachments
    FOR EACH ROW EXECUTE FUNCTION keep_archived_content();
CREATE TRIGGER keep_archived_file BEFORE DELETE ON attachments
    FOR EACH ROW WHEN (OLD.created_at IS NOT NULL) EXECUTE FUNCTION keep_archived_content();

CREATE FUNCTION keep_archived_link() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        PERFORM refuse_archived(OLD.source_id, OLD.destination_id);
        RETURN OLD;
    END IF;
    PERFORM refuse_archived(NEW.source_id, NEW.destination_id);
    RETURN NEW;
END $$;
CREATE TRIGGER keep_archived_link BEFORE INSERT OR UPDATE OR DELETE ON issue_links
    FOR EACH ROW EXECUTE FUNCTION keep_archived_link();

SELECT audit_table('projects','projects','id','name','key lead_account_id workflow_id permission_scheme_id security_scheme_id issue_type_scheme_id notification_scheme_id archived_at','description url');
