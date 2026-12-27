-- News for the pages that are open. It names an account and nothing else.
CREATE FUNCTION tell_account() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    -- The argument is the column with the account.
    PERFORM pg_notify('gidora_news', to_jsonb(CASE WHEN TG_OP = 'DELETE' THEN OLD ELSE NEW END) ->> TG_ARGV[0]);
    RETURN NULL;
END $$;

CREATE TRIGGER tell_new AFTER INSERT OR DELETE ON notifications
    FOR EACH ROW EXECUTE FUNCTION tell_account('recipient');
-- Not when only the time of an email changes.
CREATE TRIGGER tell_changed AFTER UPDATE ON notifications FOR EACH ROW
    WHEN ((OLD.read_at IS NULL) <> (NEW.read_at IS NULL) OR OLD.created_at <> NEW.created_at)
    EXECUTE FUNCTION tell_account('recipient');
CREATE TRIGGER tell_member AFTER INSERT OR UPDATE OR DELETE ON project_members
    FOR EACH ROW EXECUTE FUNCTION tell_account('account_id');
CREATE TRIGGER tell_member AFTER INSERT OR DELETE ON group_members
    FOR EACH ROW EXECUTE FUNCTION tell_account('account_id');
-- Its streams check the session again and end.
CREATE TRIGGER tell_ended AFTER DELETE ON sessions
    FOR EACH ROW EXECUTE FUNCTION tell_account('account_id');

CREATE FUNCTION tell_project() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM pg_notify('gidora_news', r.recipient) FROM (
        SELECT DISTINCT n.recipient FROM notifications n JOIN issues i ON i.id = n.issue_id WHERE i.project_id = NEW.id) r;
    RETURN NULL;
END $$;
CREATE TRIGGER tell_trash AFTER UPDATE OF deleted_at ON projects
    FOR EACH ROW WHEN ((OLD.deleted_at IS NULL) <> (NEW.deleted_at IS NULL)) EXECUTE FUNCTION tell_project();

CREATE TABLE push_settings (
    one         boolean PRIMARY KEY DEFAULT true CHECK (one),
    enabled     boolean NOT NULL DEFAULT false,
    -- Made when alerts are first turned on. Every device depends on it.
    private_key bytea,
    CHECK (NOT enabled OR private_key IS NOT NULL)
);
INSERT INTO push_settings DEFAULT VALUES;

-- A browser that shows alerts, for as long as its session lasts.
CREATE TABLE push_devices (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    session_hash bytea NOT NULL UNIQUE REFERENCES sessions ON DELETE CASCADE,
    -- Whoever knows it can send there, so it's never shown or logged.
    endpoint     text NOT NULL UNIQUE,
    public_key   bytea NOT NULL,
    secret       bytea NOT NULL,
    name         text NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sessions_account ON sessions (account_id);

CREATE TABLE push_queue (
    notification_id bigint NOT NULL REFERENCES notifications ON DELETE CASCADE,
    device_id       bigint NOT NULL REFERENCES push_devices ON DELETE CASCADE,
    created_at      timestamptz NOT NULL DEFAULT statement_timestamp(),
    due_at          timestamptz NOT NULL DEFAULT statement_timestamp() + interval '10 seconds',
    attempts        integer NOT NULL DEFAULT 0,
    PRIMARY KEY (notification_id, device_id)
);
CREATE INDEX push_queue_due ON push_queue (due_at);
CREATE INDEX push_queue_device ON push_queue (device_id);
