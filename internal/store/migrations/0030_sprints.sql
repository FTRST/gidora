-- In the order in which they are listed.
CREATE TYPE sprint_state AS ENUM ('closed', 'active', 'future');

CREATE TABLE sprints (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id   bigint NOT NULL REFERENCES projects ON DELETE CASCADE,
    name         text NOT NULL CHECK (name <> ''),
    goal         text NOT NULL DEFAULT '',
    state        sprint_state NOT NULL DEFAULT 'future',
    start_at     timestamptz,
    end_at       timestamptz,
    completed_at timestamptz,
    UNIQUE (project_id, id)
);
CREATE UNIQUE INDEX sprints_active ON sprints (project_id) WHERE state = 'active';

-- The active or future sprint that an issue is in.
ALTER TABLE issues ADD COLUMN sprint_id bigint,
    ADD FOREIGN KEY (project_id, sprint_id) REFERENCES sprints (project_id, id),
    ADD CHECK (sprint_id IS NULL OR NOT in_backlog);
CREATE INDEX issues_sprint_order ON issues (project_id, sprint_id, rank, id);

-- What each closed sprint had when it closed.
CREATE TABLE sprint_issues (
    issue_id  bigint NOT NULL REFERENCES issues ON DELETE CASCADE,
    sprint_id bigint NOT NULL REFERENCES sprints ON DELETE CASCADE,
    finished  boolean NOT NULL,
    PRIMARY KEY (issue_id, sprint_id)
);
CREATE INDEX sprint_issues_sprint ON sprint_issues (sprint_id);

INSERT INTO role_permissions (role_id, permission)
SELECT role_id, 'MANAGE_SPRINTS_PERMISSION' FROM role_permissions WHERE permission = 'SCHEDULE_ISSUES';
