CREATE TABLE workflow_schemes (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    workflow_id uuid NOT NULL REFERENCES workflows,
    version bigint NOT NULL DEFAULT 1,
    automatic boolean NOT NULL DEFAULT false
);
CREATE UNIQUE INDEX workflow_scheme_name ON workflow_schemes(lower(name));
CREATE UNIQUE INDEX automatic_scheme ON workflow_schemes(workflow_id) WHERE automatic;

CREATE TABLE workflow_overrides (
    scheme_id bigint REFERENCES workflow_schemes ON DELETE CASCADE,
    type_id integer REFERENCES issue_types,
    workflow_id uuid NOT NULL REFERENCES workflows,
    PRIMARY KEY (scheme_id,type_id)
);

INSERT INTO workflow_schemes(name,workflow_id,automatic)
SELECT name,id,true FROM workflows
WHERE id='00000000-0000-4000-8000-000000000001' OR id IN (SELECT workflow_id FROM projects)
ORDER BY (id='00000000-0000-4000-8000-000000000001') DESC;

ALTER TABLE projects ADD COLUMN workflow_scheme_id bigint REFERENCES workflow_schemes;
UPDATE projects p SET workflow_scheme_id=s.id FROM workflow_schemes s WHERE p.workflow_id=s.workflow_id;
ALTER TABLE projects ALTER COLUMN workflow_scheme_id SET NOT NULL, ALTER COLUMN workflow_scheme_id SET DEFAULT 1;
CREATE INDEX projects_by_workflow_scheme ON projects(workflow_scheme_id);

CREATE FUNCTION simple_scheme(flow uuid) RETURNS bigint LANGUAGE plpgsql AS $$
DECLARE
    result bigint;
    suffix integer := 0;
BEGIN
    LOOP
        SELECT id INTO result FROM workflow_schemes WHERE workflow_id=flow AND automatic;
        IF FOUND THEN RETURN result; END IF;
        INSERT INTO workflow_schemes(name,workflow_id,automatic)
        SELECT name || CASE WHEN suffix=0 THEN '' ELSE ' ('||suffix||')' END,flow,true FROM workflows WHERE id=flow
        ON CONFLICT DO NOTHING RETURNING id INTO result;
        IF FOUND THEN RETURN result; END IF;
        IF NOT EXISTS (SELECT FROM workflows WHERE id=flow) THEN RAISE foreign_key_violation; END IF;
        suffix := suffix+1;
    END LOOP;
END;
$$;

CREATE FUNCTION derive_workflow() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    SELECT workflow_id INTO NEW.workflow_id FROM workflow_schemes WHERE id=NEW.workflow_scheme_id FOR SHARE;
    RETURN NEW;
END;
$$;
CREATE TRIGGER derive_workflow BEFORE INSERT OR UPDATE OF workflow_scheme_id,workflow_id ON projects
FOR EACH ROW EXECUTE FUNCTION derive_workflow();

CREATE VIEW scheme_workflows AS
    SELECT id AS scheme_id,workflow_id FROM workflow_schemes
    UNION SELECT scheme_id,workflow_id FROM workflow_overrides;

CREATE FUNCTION issue_workflow(p projects, kind integer) RETURNS uuid LANGUAGE sql STABLE AS $$
    SELECT coalesce((SELECT workflow_id FROM workflow_overrides WHERE scheme_id=p.workflow_scheme_id AND type_id=kind),p.workflow_id)
$$;

SELECT audit_table('workflows','workflow_schemes','id','name','workflow_id','description');
SELECT audit_table('workflows','workflow_overrides','scheme_id',NULL,'type_id workflow_id','','scheme_id');
SELECT audit_table('projects','projects','id','name','key lead_account_id workflow_id workflow_scheme_id permission_scheme_id security_scheme_id issue_type_scheme_id notification_scheme_id type_screen_scheme_id archived_at','description url');
