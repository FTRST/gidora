ALTER TABLE notifications
    DROP CONSTRAINT notifications_kind_check,
    DROP CONSTRAINT notifications_check,
    ADD CONSTRAINT notifications_kind_check CHECK (kind IN ('assignment','status','comment','mention','rule')),
    ADD CHECK (kind = 'rule' OR actor <> recipient),
    ADD COLUMN rule_name text,
    ADD COLUMN project_key text,
    ADD COLUMN message text;

-- Separate from the inbox so deleting an issue cannot restore the budget.
CREATE TABLE automation_usage (
    project_id bigint NOT NULL REFERENCES projects ON DELETE CASCADE,
    used_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    targets integer NOT NULL
);
CREATE INDEX automation_usage_project ON automation_usage (project_id, used_at);

ALTER TABLE automation_runs ADD COLUMN queued boolean;

-- The action index refers to the current rule. Changing it drops pending work.
CREATE TABLE automation_requests (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    identifier uuid NOT NULL DEFAULT gen_random_uuid(),
    rule_id bigint NOT NULL REFERENCES automation_rules ON DELETE CASCADE,
    issue_id bigint NOT NULL REFERENCES issues ON DELETE CASCADE,
    event_id bigint NOT NULL,
    action integer NOT NULL,
    created_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    due_at timestamptz NOT NULL DEFAULT statement_timestamp(),
    attempts integer NOT NULL DEFAULT 0,
    failed boolean NOT NULL DEFAULT false
);
CREATE INDEX automation_requests_due ON automation_requests (due_at, id);
CREATE INDEX automation_requests_order ON automation_requests (rule_id, issue_id, id);
CREATE INDEX automation_requests_issue ON automation_requests (issue_id);

CREATE FUNCTION cancel_rule_requests() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM automation_requests WHERE rule_id IN
        (SELECT id FROM automation_rules WHERE project_id = NEW.id);
    RETURN NEW;
END
$$;
CREATE TRIGGER cancel_rule_requests AFTER UPDATE OF deleted_at ON projects
    FOR EACH ROW WHEN (NEW.deleted_at IS NOT NULL) EXECUTE FUNCTION cancel_rule_requests();
CREATE INDEX automation_requests_batch ON automation_requests (event_id);
