CREATE TABLE web_links (
    id       bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    issue_id bigint NOT NULL REFERENCES issues ON DELETE CASCADE,
    data     jsonb NOT NULL
);

CREATE UNIQUE INDEX web_links_global ON web_links (issue_id, (data->>'globalId'));
