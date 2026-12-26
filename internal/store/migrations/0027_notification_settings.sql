-- Only choices that differ from the usual one, which is the app and email.
CREATE TABLE notification_settings (
    account_id text NOT NULL REFERENCES users ON DELETE CASCADE,
    kind       text NOT NULL,
    choice     text NOT NULL CHECK (choice IN ('app', 'none')),
    PRIMARY KEY (account_id, kind)
);
