-- What came of each try to send an event. It has no text of the event, no names
-- and nothing that the receiver answered.
CREATE TABLE webhook_deliveries (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    webhook_id    bigint NOT NULL REFERENCES webhooks ON DELETE CASCADE,
    -- As in webhook_events, so that the event can be sent again.
    identifier    uuid NOT NULL,
    kind          text NOT NULL,
    actor         text NOT NULL,
    about         text NOT NULL,
    project_id    bigint,
    issue_id      bigint,
    change_id     bigint,
    comment_id    bigint,
    attachment_id bigint,
    sprint_id     bigint,
    -- It was about something deleted. Its text is gone, so it can't be sent again.
    gone          boolean NOT NULL,
    happened_at   timestamptz NOT NULL,
    tried_at      timestamptz NOT NULL,
    took_ms       integer NOT NULL,
    attempt       integer NOT NULL,
    -- Either the status of the answer or why there was none.
    status        integer,
    problem       text
);
CREATE INDEX webhook_deliveries_order ON webhook_deliveries (webhook_id, id);

-- For an event that someone sends again: when it happened, if that isn't when it
-- was queued, and how often it was tried before.
ALTER TABLE webhook_events ADD COLUMN happened_at timestamptz, ADD COLUMN earlier integer NOT NULL DEFAULT 0;
