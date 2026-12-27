CREATE TABLE issue_votes (
    issue_id bigint NOT NULL REFERENCES issues ON DELETE CASCADE,
    account_id text NOT NULL REFERENCES users ON DELETE CASCADE,
    PRIMARY KEY (issue_id, account_id)
);
