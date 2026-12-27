CREATE TABLE development (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    client text NOT NULL REFERENCES oauth_apps,
    kind text NOT NULL,
    repository text NOT NULL,
    entity text NOT NULL,
    environment text NOT NULL,
    run bigint NOT NULL,
    version bigint NOT NULL,
    updated timestamptz NOT NULL,
    properties text[] NOT NULL,
    data jsonb NOT NULL,
    UNIQUE (client, repository, kind, entity, environment, run)
);

CREATE TABLE development_links (
    item bigint NOT NULL REFERENCES development ON DELETE CASCADE,
    issue_id bigint NOT NULL REFERENCES issues ON DELETE CASCADE,
    PRIMARY KEY (item, issue_id)
);
CREATE INDEX development_by_issue ON development_links(issue_id);
