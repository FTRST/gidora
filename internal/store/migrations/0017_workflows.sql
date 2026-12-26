CREATE TABLE workflows (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    version bigint NOT NULL DEFAULT 1,
    transitions jsonb NOT NULL
);
CREATE UNIQUE INDEX workflow_name ON workflows (lower(name));

CREATE TABLE workflow_statuses (
    workflow_id uuid REFERENCES workflows ON DELETE CASCADE,
    status_id integer REFERENCES statuses,
    position integer NOT NULL,
    PRIMARY KEY (workflow_id, status_id)
);

INSERT INTO workflows (id, name, transitions)
SELECT '00000000-0000-4000-8000-000000000001', 'Default',
    '[{"id":"0","name":"Create","type":"INITIAL","toStatusReference":"1"}]'::jsonb ||
    jsonb_agg(jsonb_build_object('id', id::text, 'name', name, 'type', 'GLOBAL',
        'toStatusReference', id::text) ORDER BY position, id)
FROM statuses;

INSERT INTO workflow_statuses
SELECT w.id, s.id, s.position FROM workflows w CROSS JOIN statuses s;

ALTER TABLE projects ADD COLUMN workflow_id uuid NOT NULL REFERENCES workflows
    DEFAULT '00000000-0000-4000-8000-000000000001';
CREATE INDEX issues_status ON issues(status_id);
