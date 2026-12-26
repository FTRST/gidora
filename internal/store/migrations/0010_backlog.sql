ALTER TABLE issues ADD COLUMN in_backlog boolean NOT NULL DEFAULT false
    CHECK (NOT in_backlog OR status_id = 1);

CREATE INDEX issues_backlog_order ON issues (project_id, in_backlog, rank, id);
