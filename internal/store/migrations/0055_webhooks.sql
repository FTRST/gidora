-- Other systems that hear of changes.
CREATE TABLE webhooks (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name          text NOT NULL,
    -- Both can be secrets, so they never appear in a log.
    url           text NOT NULL,
    secret        text NOT NULL DEFAULT '',
    events        text[] NOT NULL,
    jql           text NOT NULL DEFAULT '',
    -- What is sent is what this person can see.
    owner         text NOT NULL REFERENCES users ON DELETE CASCADE,
    active        boolean NOT NULL DEFAULT true,
    created_at    timestamptz NOT NULL DEFAULT now(),
    -- Why the server turned it off, and what the search said about the JQL.
    stopped       text CHECK (stopped IN ('unreachable', 'invalidQuery')),
    query_problem text,
    -- Nothing is sent before due_at. A sender moves it ahead while it works, and
    -- turn tells it whether another one has taken over since.
    due_at        timestamptz NOT NULL DEFAULT now(),
    turn          bigint NOT NULL DEFAULT 0,
    -- About the tries since the last success.
    failures      integer NOT NULL DEFAULT 0,
    failing_since timestamptz,
    -- About the last try: when, and either the status of the answer or why there was none.
    tried_at      timestamptz,
    status        integer,
    problem       text,
    -- Events given up since it was last turned on.
    lost          bigint NOT NULL DEFAULT 0,
    CHECK (stopped IS NULL OR NOT active)
);

-- An event that one webhook still has to hear of. The IDs aren't foreign keys,
-- because an event can outlive what it is about.
CREATE TABLE webhook_events (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    webhook_id    bigint NOT NULL REFERENCES webhooks ON DELETE CASCADE,
    -- The same in every try, for the receiver.
    identifier    uuid NOT NULL DEFAULT gen_random_uuid(),
    kind          text NOT NULL,
    actor         text NOT NULL,
    -- Events about the same thing are sent in the order of their IDs.
    about         text NOT NULL,
    project_id    bigint,
    issue_id      bigint,
    change_id     bigint,
    comment_id    bigint,
    attachment_id bigint,
    sprint_id     bigint,
    -- Only for something that was deleted.
    body          json,
    created_at    timestamptz NOT NULL DEFAULT clock_timestamp(),
    due_at        timestamptz NOT NULL DEFAULT clock_timestamp(),
    attempts      integer NOT NULL DEFAULT 0
);
CREATE INDEX webhook_events_order ON webhook_events (webhook_id, id);
CREATE INDEX webhook_events_about ON webhook_events (webhook_id, about, id);
