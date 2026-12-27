CREATE SEQUENCE screen_tab_ids;
ALTER TABLE screens ADD COLUMN description text NOT NULL DEFAULT '',
    ADD COLUMN tabs jsonb NOT NULL DEFAULT jsonb_build_array(jsonb_build_object('id',nextval('screen_tab_ids'),'name','Main'));

CREATE TABLE screen_schemes (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    screens jsonb NOT NULL,
    automatic boolean NOT NULL DEFAULT false
);
CREATE UNIQUE INDEX screen_scheme_names ON screen_schemes(lower(name));
CREATE TABLE type_screen_schemes (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    mappings jsonb NOT NULL,
    automatic boolean NOT NULL DEFAULT false
);
CREATE UNIQUE INDEX type_screen_scheme_names ON type_screen_schemes(lower(name));
INSERT INTO screen_schemes(name,screens) VALUES ('Default','{"default":1}');
INSERT INTO type_screen_schemes(name,mappings) VALUES ('Default','{"default":1}');
ALTER TABLE projects ADD COLUMN type_screen_scheme_id bigint NOT NULL DEFAULT 1 REFERENCES type_screen_schemes;

CREATE SEQUENCE screen_choice_names;
INSERT INTO screen_schemes(name,screens,automatic)
SELECT 'Screen ' || nextval('screen_choice_names'), jsonb_build_object('default',screen_id), true
FROM (SELECT DISTINCT screen_id FROM screen_assignments WHERE screen_id <> 1) a;

DO $$
DECLARE
    item record;
    scheme bigint;
BEGIN
    FOR item IN SELECT project_id, '{"default":1}'::jsonb ||
        jsonb_object_agg(coalesce(nullif(type_id,''),'default'),s.id) AS choices
        FROM screen_assignments a JOIN screen_schemes s ON (s.screens->>'default')::bigint = a.screen_id
        GROUP BY project_id
    LOOP
        INSERT INTO type_screen_schemes(name,mappings,automatic)
        VALUES ('Forms ' || nextval('screen_choice_names'),item.choices,true) RETURNING id INTO scheme;
        UPDATE projects SET type_screen_scheme_id = scheme WHERE id=item.project_id;
    END LOOP;
END;
$$;
DROP TABLE screen_assignments;

SELECT audit_table('fields','screen_schemes','id','name','screens','description');
SELECT audit_table('fields','type_screen_schemes','id','name','mappings','description');
SELECT audit_table('fields','screens','id','name','fields tabs','description');
SELECT audit_table('projects','projects','id','name','key lead_account_id workflow_id permission_scheme_id security_scheme_id issue_type_scheme_id notification_scheme_id type_screen_scheme_id archived_at','description url');
