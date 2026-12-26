ALTER TABLE users
    -- An IANA name. Only Gidora computes with it, never the database.
    ADD COLUMN time_zone        text NOT NULL DEFAULT 'UTC',
    -- When the summary goes out in that zone, such as 08:30. NULL sends emails at once.
    ADD COLUMN email_daily      text CHECK (email_daily ~ '^([01][0-9]|2[0-3]):[03]0$'),
    ADD COLUMN quiet_from       text CHECK (quiet_from ~ '^([01][0-9]|2[0-3]):[03]0$'),
    ADD COLUMN quiet_to         text CHECK (quiet_to ~ '^([01][0-9]|2[0-3]):[03]0$'),
    -- The days on which quiet hours start. Sunday is 0.
    ADD COLUMN quiet_days       integer[] NOT NULL DEFAULT '{}',
    -- The last email about several things that had waited.
    ADD COLUMN email_summary_at timestamptz,
    ADD CONSTRAINT users_quiet_check CHECK (
        (quiet_from IS NULL) = (quiet_to IS NULL) AND (quiet_from IS NULL OR quiet_from <> quiet_to AND quiet_days <> '{}'));

-- Set for emails that wait for the summary or for the end of quiet hours.
ALTER TABLE notifications ADD COLUMN email_held_until timestamptz;
CREATE INDEX notifications_waiting ON notifications (recipient) WHERE email_at IS NOT NULL;

-- Only choices that differ from the general ones.
CREATE TABLE notification_project_settings (
    account_id text NOT NULL REFERENCES users ON DELETE CASCADE,
    project_id bigint NOT NULL REFERENCES projects ON DELETE CASCADE,
    kind       text NOT NULL,
    choice     text NOT NULL CHECK (choice IN ('all', 'app', 'none')),
    PRIMARY KEY (account_id, project_id, kind)
);
CREATE INDEX notification_project_settings_project ON notification_project_settings (project_id);
