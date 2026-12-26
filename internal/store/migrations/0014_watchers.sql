ALTER TABLE users ADD COLUMN auto_watch boolean NOT NULL DEFAULT true;

-- A false row keeps later comments and assignments from undoing a stop.
CREATE TABLE issue_watchers (
    issue_id bigint NOT NULL REFERENCES issues ON DELETE CASCADE,
    account_id text NOT NULL REFERENCES users ON DELETE CASCADE,
    watching boolean NOT NULL,
    PRIMARY KEY (issue_id, account_id)
);

INSERT INTO issue_watchers (issue_id, account_id, watching)
SELECT i.id, person, true
FROM issues i CROSS JOIN LATERAL unnest(ARRAY[i.reporter_account_id, i.assignee_account_id]) person
WHERE person IS NOT NULL AND i.project_id IN (SELECT visible_projects(person))
ON CONFLICT DO NOTHING;

CREATE FUNCTION watcher_ids(issue bigint, project bigint) RETURNS text[]
LANGUAGE sql STABLE AS $$
    SELECT array_agg(w.account_id ORDER BY w.account_id)
    FROM issue_watchers w JOIN users u USING (account_id)
    WHERE w.issue_id = issue AND w.watching AND u.active
      AND project IN (SELECT visible_projects(w.account_id))
$$;
