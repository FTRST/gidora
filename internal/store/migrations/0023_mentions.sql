-- A mention can be in a comment, or in the description.
ALTER TABLE notifications
    DROP CONSTRAINT notifications_kind_check,
    DROP CONSTRAINT notifications_check1,
    ADD CONSTRAINT notifications_kind_check CHECK (kind IN ('assignment', 'status', 'comment', 'mention')),
    ADD CONSTRAINT notifications_comment_check CHECK (
        CASE kind WHEN 'comment' THEN comment_id IS NOT NULL WHEN 'mention' THEN true ELSE comment_id IS NULL END);
