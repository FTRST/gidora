-- Rules that change issues by themselves.
CREATE TABLE automation_rules (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id bigint NOT NULL REFERENCES projects ON DELETE CASCADE,
    name       text NOT NULL,
    event      text NOT NULL CHECK (event IN ('created', 'changed', 'moved', 'commented')),
    jql        text NOT NULL DEFAULT '',
    actions    jsonb NOT NULL, -- a list of Action in internal/rules
    -- It acts for this person, with their rights when it runs.
    actor      text NOT NULL REFERENCES users ON DELETE CASCADE,
    active     boolean NOT NULL,
    -- Why the server turned it off, and what was wrong.
    stopped    text CHECK (stopped IN ('account', 'access', 'permission', 'invalidAction', 'invalidQuery', 'failing')),
    problem    text,
    failures   integer NOT NULL DEFAULT 0, -- since the last success
    version    integer NOT NULL DEFAULT 1, -- changes when someone saves it
    created_at timestamptz NOT NULL DEFAULT now(),
    changed_at timestamptz NOT NULL DEFAULT now(),
    CHECK (stopped IS NULL OR NOT active)
);
CREATE INDEX automation_rules_project ON automation_rules (project_id);

-- An event that one rule still has to look at. It is deleted in the transaction
-- of the run.
CREATE TABLE automation_events (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    rule_id    bigint NOT NULL REFERENCES automation_rules ON DELETE CASCADE,
    project_id bigint NOT NULL REFERENCES projects ON DELETE CASCADE,
    issue_id   bigint NOT NULL REFERENCES issues ON DELETE CASCADE,
    change_id  bigint,
    comment_id bigint,
    -- The rules that led to it, and the event whose run did. One run starts
    -- another rule once.
    chain      bigint[] NOT NULL,
    cause      bigint,
    attempts   integer NOT NULL DEFAULT 0,
    due_at     timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (cause, rule_id)
);
CREATE INDEX automation_events_order ON automation_events (project_id, id);
CREATE INDEX automation_events_rule ON automation_events (rule_id);
CREATE INDEX automation_events_issue ON automation_events (issue_id);

CREATE TABLE automation_runs (
    id       bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    rule_id  bigint NOT NULL REFERENCES automation_rules ON DELETE CASCADE,
    issue_id bigint NOT NULL REFERENCES issues ON DELETE CASCADE,
    ran_at   timestamptz NOT NULL DEFAULT clock_timestamp(),
    -- What went wrong, and in which action, from 1. Without a problem it worked.
    action   integer,
    problem  text
);
CREATE INDEX automation_runs_rule ON automation_runs (rule_id, id);
CREATE INDEX automation_runs_issue ON automation_runs (issue_id);

-- The rule that did it. It isn't a foreign key, because this outlives the rule.
ALTER TABLE issue_changes ADD COLUMN rule_id bigint;
ALTER TABLE comments ADD COLUMN rule_id bigint;
