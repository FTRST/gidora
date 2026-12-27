-- Values that programs keep next to things in the tracker. Each table points at
-- its thing and goes away with it.
CREATE TABLE issue_properties (
    issue_id bigint NOT NULL REFERENCES issues ON DELETE CASCADE,
    key      text NOT NULL,
    value    jsonb NOT NULL,
    set_by   text NOT NULL,
    set_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (issue_id, key)
);

CREATE TABLE comment_properties (
    comment_id bigint NOT NULL REFERENCES comments ON DELETE CASCADE,
    key        text NOT NULL,
    value      jsonb NOT NULL,
    set_by     text NOT NULL,
    set_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (comment_id, key)
);

CREATE TABLE project_properties (
    project_id bigint NOT NULL REFERENCES projects ON DELETE CASCADE,
    key        text NOT NULL,
    value      jsonb NOT NULL,
    set_by     text NOT NULL,
    set_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, key)
);

CREATE TABLE board_properties (
    board_id bigint NOT NULL REFERENCES boards ON DELETE CASCADE,
    key      text NOT NULL,
    value    jsonb NOT NULL,
    set_by   text NOT NULL,
    set_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (board_id, key)
);

CREATE TABLE sprint_properties (
    sprint_id bigint NOT NULL REFERENCES sprints ON DELETE CASCADE,
    key       text NOT NULL,
    value     jsonb NOT NULL,
    set_by    text NOT NULL,
    set_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (sprint_id, key)
);

CREATE TABLE user_properties (
    account_id text NOT NULL REFERENCES users ON DELETE CASCADE,
    key        text NOT NULL,
    value      jsonb NOT NULL,
    set_by     text NOT NULL,
    set_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (account_id, key)
);

CREATE TABLE issue_type_properties (
    type_id integer NOT NULL REFERENCES issue_types ON DELETE CASCADE,
    key     text NOT NULL,
    value   jsonb NOT NULL,
    set_by  text NOT NULL,
    set_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (type_id, key)
);
