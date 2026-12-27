-- Changes to a workflow that nobody uses until they are published.
CREATE TABLE workflow_drafts (
    workflow_id  uuid PRIMARY KEY REFERENCES workflows ON DELETE CASCADE,
    -- Random, so that a draft that was discarded and started again is never taken for the old one.
    revision     uuid NOT NULL DEFAULT gen_random_uuid(),
    -- The version of the workflow that the draft would replace.
    base_version bigint NOT NULL,
    -- Statuses, transitions and replacements. New statuses have no row of their own yet.
    content      jsonb NOT NULL,
    changed_by   text NOT NULL REFERENCES users,
    changed_at   timestamptz NOT NULL DEFAULT now()
);
