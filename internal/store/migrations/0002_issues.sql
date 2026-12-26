-- Counts up only, so the key of a deleted issue is never used again.
ALTER TABLE projects ADD COLUMN last_issue_number integer NOT NULL DEFAULT 0;

CREATE TABLE issues (
    id                  bigint GENERATED ALWAYS AS IDENTITY (START WITH 10000) PRIMARY KEY,
    project_id          bigint NOT NULL REFERENCES projects ON DELETE CASCADE,
    number              integer NOT NULL, -- the 12 in DEMO-12
    type_id             integer NOT NULL, -- these three are listed in internal/metadata
    status_id           integer NOT NULL,
    priority_id         integer NOT NULL,
    summary             text NOT NULL,
    description         jsonb,
    assignee_account_id text REFERENCES users,
    reporter_account_id text NOT NULL REFERENCES users,
    labels              text[] NOT NULL DEFAULT '{}',
    due_date            date,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    UNIQUE (project_id, number)
);
CREATE INDEX issues_assignee ON issues (assignee_account_id);
