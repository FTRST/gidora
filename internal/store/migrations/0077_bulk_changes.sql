CREATE TABLE bulk_jobs (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner text NOT NULL REFERENCES users ON DELETE CASCADE,
    action text NOT NULL,
    edits jsonb NOT NULL,
    notify boolean NOT NULL,
    status text NOT NULL DEFAULT 'ENQUEUED',
    created timestamptz NOT NULL DEFAULT now(),
    updated timestamptz NOT NULL DEFAULT now(),
    finished timestamptz
);
CREATE UNIQUE INDEX one_bulk_job ON bulk_jobs(owner) WHERE finished IS NULL;
CREATE INDEX bulk_expiry ON bulk_jobs(finished);

-- Keep the result even if this job deletes the issue.
CREATE TABLE bulk_items (
    job bigint NOT NULL REFERENCES bulk_jobs ON DELETE CASCADE,
    position integer NOT NULL,
    issue_id bigint NOT NULL,
    transition text NOT NULL,
    failure text, -- null while waiting, empty on success
    PRIMARY KEY(job, position)
);
CREATE INDEX bulk_pending ON bulk_items(job, position) WHERE failure IS NULL;

CREATE TABLE bulk_recipients (
    job bigint NOT NULL REFERENCES bulk_jobs ON DELETE CASCADE,
    recipient text NOT NULL REFERENCES users ON DELETE CASCADE,
    issue_id bigint NOT NULL REFERENCES issues ON DELETE CASCADE,
    kind text NOT NULL,
    change_id bigint NOT NULL REFERENCES issue_changes ON DELETE CASCADE,
    PRIMARY KEY(job, recipient, issue_id)
);
ALTER TABLE notifications ADD COLUMN bulk_ids bigint[];
ALTER TABLE notifications ADD COLUMN bulk_kinds text[];
