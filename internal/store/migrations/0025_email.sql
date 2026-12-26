ALTER TABLE users
    -- The language of emails. NULL until the web app has said which one it uses.
    ADD COLUMN language            text,
    ADD COLUMN email_notifications boolean NOT NULL DEFAULT true,
    -- In every email. Whoever has it can only turn this person's emails off.
    ADD COLUMN email_stop          text NOT NULL DEFAULT gen_random_uuid()::text UNIQUE;

-- When to send the email. NULL when there is nothing to send, as for the
-- notifications that exist already.
ALTER TABLE notifications
    ADD COLUMN email_at       timestamptz,
    ADD COLUMN email_attempts integer NOT NULL DEFAULT 0;
ALTER TABLE notifications ALTER COLUMN email_at SET DEFAULT statement_timestamp() + interval '1 minute';
CREATE INDEX notifications_email ON notifications (email_at) WHERE email_at IS NOT NULL;
