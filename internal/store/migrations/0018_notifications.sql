CREATE TABLE notifications (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    recipient    text NOT NULL REFERENCES users ON DELETE CASCADE,
    issue_id     bigint NOT NULL REFERENCES issues ON DELETE CASCADE,
    kind         text NOT NULL CHECK (kind IN ('assignment', 'status', 'comment')),
    actor        text NOT NULL REFERENCES users ON DELETE CASCADE,
    change_id    bigint REFERENCES issue_changes ON DELETE CASCADE,
    comment_id   bigint REFERENCES comments ON DELETE CASCADE,
    created_at   timestamptz NOT NULL DEFAULT statement_timestamp(),
    read_at      timestamptz,
    CHECK (actor <> recipient),
    CHECK ((kind = 'comment') = (comment_id IS NOT NULL)),
    CHECK (kind <> 'comment' OR change_id IS NULL),
    CHECK (kind <> 'status' OR change_id IS NOT NULL)
);

CREATE INDEX notifications_page ON notifications (recipient, created_at, id);
CREATE INDEX notifications_unread ON notifications (recipient, created_at, id) WHERE read_at IS NULL;
CREATE INDEX notifications_expiry ON notifications (created_at);
CREATE INDEX notifications_issue ON notifications (issue_id);
CREATE INDEX notifications_actor ON notifications (actor);
CREATE UNIQUE INDEX notifications_change ON notifications (change_id, recipient) WHERE change_id IS NOT NULL;
CREATE UNIQUE INDEX notifications_comment ON notifications (comment_id, recipient) WHERE comment_id IS NOT NULL;
