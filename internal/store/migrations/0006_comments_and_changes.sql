CREATE TABLE comments (
    id                bigint GENERATED ALWAYS AS IDENTITY (START WITH 10000) PRIMARY KEY,
    issue_id          bigint NOT NULL REFERENCES issues ON DELETE CASCADE,
    author_account_id text NOT NULL REFERENCES users,
    body              jsonb NOT NULL,
    created_at        timestamptz NOT NULL,
    edited_at         timestamptz -- null until its author changes it
);
CREATE INDEX comments_issue_id ON comments (issue_id, id);

-- One row for each save that changed something. Issues from before this table
-- have no history.
CREATE TABLE issue_changes (
    id                bigint GENERATED ALWAYS AS IDENTITY (START WITH 10000) PRIMARY KEY,
    issue_id          bigint NOT NULL REFERENCES issues ON DELETE CASCADE,
    author_account_id text NOT NULL REFERENCES users,
    created_at        timestamptz NOT NULL,
    items             jsonb NOT NULL -- a list of Change in internal/issues
);
CREATE INDEX issue_changes_issue_id ON issue_changes (issue_id, id);
