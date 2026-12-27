-- One row: what administrators choose about emails.
CREATE TABLE email_settings (
    one          boolean PRIMARY KEY DEFAULT true CHECK (one),
    -- Whether an email about a comment has the comment's text.
    comment_text boolean NOT NULL DEFAULT false
);
INSERT INTO email_settings DEFAULT VALUES;
