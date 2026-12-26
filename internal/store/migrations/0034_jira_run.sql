CREATE TABLE jira_run (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    id text NOT NULL,
    owner integer NOT NULL,
    site text NOT NULL,
    email text NOT NULL,
    started_by text NOT NULL REFERENCES users,
    started_at timestamptz NOT NULL DEFAULT now(),
    ended_at timestamptz,
    step text NOT NULL CHECK (step IN ('checking','checked','importing','paused','failed','done')),
    importing boolean NOT NULL,
    stop boolean NOT NULL DEFAULT false,
    problem text NOT NULL DEFAULT '',
    projects jsonb NOT NULL,
    people jsonb NOT NULL
);
