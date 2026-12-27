CREATE TABLE workflow_history (
    workflow_id uuid REFERENCES workflows ON DELETE CASCADE,
    version bigint NOT NULL,
    written_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    document jsonb NOT NULL,
    PRIMARY KEY (workflow_id, version)
);

SELECT audit_table('workflows','workflow_history','workflow_id',NULL,'version','','workflow_id');

-- Call after all the statuses of this version are in place.
CREATE FUNCTION snapshot_workflow(flow uuid) RETURNS void LANGUAGE plpgsql AS $$
DECLARE
    global_scope jsonb := '{"type":"GLOBAL"}';
BEGIN
    INSERT INTO workflow_history (workflow_id, version, document)
    SELECT w.id, w.version, jsonb_build_object(
        'workflows', jsonb_build_array(jsonb_build_object(
            'id', w.id, 'name', w.name, 'description', w.description, 'scope', global_scope,
            'version', jsonb_build_object('id', w.id, 'versionNumber', w.version),
            'transitions', w.transitions, 'statuses', refs)),
        'statuses', details)
    FROM workflows w CROSS JOIN LATERAL (
        SELECT jsonb_agg(jsonb_build_object('statusReference', s.id::text) ORDER BY ws.position,s.id) refs,
            jsonb_agg(jsonb_build_object('id', s.id::text, 'statusReference', s.id::text,
                'name', s.name, 'description', s.description, 'scope', global_scope,
                'statusCategory', CASE s.category WHEN 'new' THEN 'TODO'
                    WHEN 'done' THEN 'DONE' ELSE 'IN_PROGRESS' END) ORDER BY ws.position,s.id) details
        FROM workflow_statuses ws JOIN statuses s ON s.id = ws.status_id
        WHERE ws.workflow_id = w.id
    ) entries WHERE w.id = flow;

    DELETE FROM workflow_history WHERE workflow_id = flow AND
        (written_at < now() - interval '365 days' OR version IN (
            SELECT version FROM workflow_history WHERE workflow_id = flow ORDER BY version DESC OFFSET 20));
END;
$$;
