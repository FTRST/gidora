CREATE TABLE server_settings (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    days integer NOT NULL DEFAULT 180 CHECK (days BETWEEN 30 AND 3650),
    message text NOT NULL DEFAULT '' CHECK (length(message) <= 500),
    enabled boolean NOT NULL DEFAULT false,
    dismissible boolean NOT NULL DEFAULT true,
    visibility text NOT NULL DEFAULT 'private' CHECK (visibility IN ('private','public')),
    revision uuid NOT NULL DEFAULT gen_random_uuid()
);
INSERT INTO server_settings DEFAULT VALUES;

-- No foreign keys. Removing an object must leave its history intact.
CREATE TABLE audit_entries (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    created timestamptz NOT NULL DEFAULT clock_timestamp(),
    actor text NOT NULL,
    actor_name text NOT NULL,
    origin text NOT NULL,
    category text NOT NULL,
    action text NOT NULL,
    object_type text NOT NULL,
    object_id text NOT NULL,
    object_name text NOT NULL,
    project_id bigint,
    changes jsonb NOT NULL,
    words tsvector NOT NULL
);
CREATE INDEX audit_time ON audit_entries (created DESC, id DESC);
CREATE INDEX audit_person ON audit_entries (actor, created DESC, id DESC);
CREATE INDEX audit_category ON audit_entries (category, created DESC, id DESC);
CREATE INDEX audit_words ON audit_entries USING gin (words);

CREATE FUNCTION protect_audit() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' AND current_setting('gidora.cleanup', true) = 'on'
       AND OLD.created < now() - (SELECT days FROM server_settings) * interval '24 hours' THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'Administrative history is read only';
END;
$$;
CREATE TRIGGER protect_audit BEFORE UPDATE OR DELETE ON audit_entries
    FOR EACH ROW EXECUTE FUNCTION protect_audit();
CREATE TRIGGER keep_audit BEFORE TRUNCATE ON audit_entries
    FOR EACH STATEMENT EXECUTE FUNCTION protect_audit();

CREATE FUNCTION expire_audit() RETURNS void LANGUAGE plpgsql AS $$
DECLARE
    keep integer;
BEGIN
    SELECT days INTO keep FROM server_settings FOR SHARE;
    PERFORM set_config('gidora.cleanup','on',true);
    DELETE FROM audit_entries WHERE created < now() - keep * interval '24 hours';
    PERFORM set_config('gidora.cleanup','off',true);
END;
$$;

-- Display names can be email addresses, especially on imported accounts.
CREATE FUNCTION audit_label(v text) RETURNS text LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE WHEN v LIKE '%@%' OR v LIKE '%://%' THEN '' ELSE coalesce(v,'') END
$$;

-- Entries keep the names of the time, because an ID means nothing to a reader and
-- its object can be gone later. A name comes with its ID, since names change.
CREATE FUNCTION audit_name(kind text, field text, v text) RETURNS text LANGUAGE plpgsql STABLE AS $$
DECLARE
    source text := CASE
        WHEN field IN ('account_id','lead_account_id','owner','actor') THEN 'users'
        WHEN field = 'scheme_id' AND kind LIKE 'security%' THEN 'security_schemes'
        WHEN field = 'scheme_id' AND kind LIKE 'permission%' THEN 'permission_schemes'
        WHEN field = 'scheme_id' THEN 'issue_type_schemes'
        ELSE CASE field WHEN 'group_id' THEN 'groups' WHEN 'role_id' THEN 'roles' WHEN 'project_id' THEN 'projects'
            WHEN 'workflow_id' THEN 'workflows' WHEN 'status_id' THEN 'statuses' WHEN 'type_id' THEN 'issue_types'
            WHEN 'default_type_id' THEN 'issue_types' WHEN 'field_id' THEN 'custom_fields' WHEN 'context_id' THEN 'field_contexts'
            WHEN 'screen_id' THEN 'screens' WHEN 'level_id' THEN 'security_levels' WHEN 'permission_scheme_id' THEN 'permission_schemes'
            WHEN 'security_scheme_id' THEN 'security_schemes' WHEN 'issue_type_scheme_id' THEN 'issue_type_schemes' END END;
    found text;
BEGIN
    IF source IS NULL OR v IS NULL THEN RETURN NULL; END IF;
    IF source = 'users' THEN
        SELECT display_name INTO found FROM users WHERE account_id = v;
    ELSE
        EXECUTE format('SELECT name FROM %I WHERE id::text = %L', source, v) INTO found;
    END IF;
    RETURN nullif(audit_label(found), '');
END;
$$;

CREATE FUNCTION append_audit(section text, kind text, operation text, previous jsonb, current_values jsonb,
                             hidden text[]) RETURNS void LANGUAGE plpgsql AS $$
DECLARE
    item jsonb := coalesce(current_values, previous);
    object_key text := item->>'id';
    label text := audit_label(item->>'name');
    person text := audit_label(current_setting('gidora.actor_name'));
    account text := current_setting('gidora.actor');
    source text := current_setting('gidora.origin');
    -- These rows join two things, or belong to one that can have several.
    joined text := CASE kind WHEN 'group_members' THEN 'group_id' WHEN 'project_groups' THEN 'group_id' WHEN 'project_members' THEN 'account_id'
        WHEN 'permission_grants' THEN 'scheme_id' WHEN 'security_members' THEN 'level_id' WHEN 'workflow_statuses' THEN 'workflow_id'
        WHEN 'issue_type_scheme_items' THEN 'scheme_id' WHEN 'field_context_projects' THEN 'context_id' WHEN 'screen_assignments' THEN 'screen_id'
        WHEN 'provider_groups' THEN 'group_id' WHEN 'oidc_links' THEN 'account_id' WHEN 'scim_users' THEN 'account_id'
        WHEN 'scim_group_members' THEN 'group_id' END;
    verb text := CASE WHEN operation = 'UPDATE' THEN 'changed' WHEN joined IS NULL THEN CASE operation WHEN 'INSERT' THEN 'created' ELSE 'deleted' END
        WHEN operation = 'INSERT' THEN 'added' ELSE 'removed' END;
    delta jsonb;
BEGIN
    IF label = '' THEN
        label := coalesce(audit_name(kind, coalesce(joined, CASE kind WHEN 'workflow_drafts' THEN 'workflow_id' END),
            coalesce(item->>joined, object_key)), '');
    END IF;
    IF operation = 'UPDATE' THEN
        IF previous->'trashed' IS DISTINCT FROM item->'trashed' THEN
            verb := CASE WHEN (item->>'trashed')::boolean THEN 'trashed' ELSE 'restored' END;
        ELSIF previous->'actor' IS DISTINCT FROM item->'actor' THEN
            verb := 'takenOver';
        ELSIF previous->'active' IS DISTINCT FROM item->'active' THEN
            verb := CASE WHEN (item->>'active')::boolean THEN 'enabled' ELSE 'disabled' END;
        ELSIF previous->'administrator' IS DISTINCT FROM item->'administrator' THEN
            verb := CASE WHEN (item->>'administrator')::boolean THEN 'promoted' ELSE 'demoted' END;
        ELSIF 'password' = ANY(hidden) THEN
            verb := 'passwordSet';
        END IF;
    END IF;

    SELECT jsonb_agg(jsonb_strip_nulls(jsonb_build_object(
        'fieldName', field, 'changedFrom', coalesce(audit_name(kind, field, before_value) || ' (' || before_value || ')', audit_label(before_value)),
        'changedTo', coalesce(audit_name(kind, field, after_value) || ' (' || after_value || ')', audit_label(after_value))
    )) ORDER BY field) INTO delta
    FROM (
        SELECT key AS field, previous->>key AS before_value, current_values->>key AS after_value
        FROM jsonb_object_keys(item) AS key
        WHERE key <> 'id' AND previous->>key IS DISTINCT FROM current_values->>key
        UNION ALL
        SELECT field, NULL, NULL FROM unnest(hidden) AS field WHERE field IS NOT NULL
    ) AS differences;
    IF delta IS NULL AND operation = 'UPDATE' THEN RETURN; END IF;
    INSERT INTO audit_entries(actor,actor_name,origin,category,action,object_type,object_id,object_name,project_id,changes,words)
    VALUES (account,person,source,section,verb,kind,object_key,label,(item->>'project_id')::bigint,
            coalesce(delta,'[]'),to_tsvector('simple',concat_ws(' ',account,person,source,section,verb,kind,object_key,label,delta)));
END;
$$;

-- Compile a separate writer for each allowed projection. New columns never
-- enter history automatically. Compare sensitive fields without serializing
-- them, even temporarily. Only transactions attributed by audit.Record opt in.
DO $$
DECLARE
    spec record;
    projection text;
    markers text;
BEGIN
    FOR spec IN SELECT * FROM (VALUES
        ('people','users','account_id','display_name','active administrator','email password_hash reset_hash'),
        ('people','groups','id','name','',''),
        ('people','group_members','group_id',NULL,'account_id',''),
        ('access','roles','id','name','position','description'),
        ('access','role_default','singleton',NULL,'role_id',''),
        ('access','project_groups','group_id',NULL,'project_id role_id',''),
        ('access','project_members','account_id',NULL,'project_id role_id',''),
        ('access','permission_schemes','id','name','','description'),
        ('access','permission_default','singleton',NULL,'scheme_id',''),
        ('access','permission_grants','id',NULL,'scheme_id permission holder role_id group_id account_id field_id',''),
        ('access','security_schemes','id','name','','description'),
        ('access','security_levels','id','name','scheme_id is_default','description'),
        ('access','security_members','id',NULL,'level_id holder role_id group_id account_id',''),
        ('projects','projects','id','name','key lead_account_id workflow_id permission_scheme_id security_scheme_id issue_type_scheme_id','description url'),
        ('workflows','statuses','id','name','category position','description'),
        ('workflows','workflows','id','name','version','description transitions'),
        ('workflows','workflow_statuses','workflow_id',NULL,'status_id position',''),
        ('workflows','workflow_drafts','workflow_id',NULL,'revision base_version','content'),
        ('fields','resolutions','id','name','position is_default','description'),
        ('fields','issue_link_types','id','name','inward outward',''),
        ('fields','issue_types','id','name','icon','description'),
        ('fields','issue_type_schemes','id','name','default_type_id','description'),
        ('fields','issue_type_scheme_items','scheme_id',NULL,'type_id position',''),
        ('fields','custom_fields','id','name','kind trashed','description'),
        ('fields','field_contexts','id','name','field_id all_projects type_ids','description default_value'),
        ('fields','field_context_projects','context_id',NULL,'project_id field_id',''),
        ('fields','custom_options','id','value','field_id context_id position disabled',''),
        ('fields','screens','id','name','fields',''),
        ('fields','screen_assignments','screen_id',NULL,'project_id type_id',''),
        ('signIn','sign_in_settings','one',NULL,'passwords administrator_groups groups_provider groups_source',''),
        ('signIn','account_domains','provider','domain','',''),
        ('signIn','provider_groups','group_id','provider_group','',''),
        ('signIn','oidc_links','account_id',NULL,'','issuer'),
        ('signIn','scim_access','provider',NULL,'','token_hash'),
        ('signIn','scim_users','account_id',NULL,'provider active blocked deleted','user_name external_id'),
        ('signIn','scim_groups','id','name','provider','external_id'),
        ('signIn','scim_group_members','group_id',NULL,'account_id',''),
        ('settings','push_settings','one',NULL,'enabled',''),
        ('settings','email_settings','one',NULL,'comment_text',''),
        ('settings','server_settings','singleton',NULL,'days visibility enabled dismissible','message'),
        ('webhooks','webhooks','id','name','owner active events stopped','secret jql'),
        ('automation','automation_rules','id','name','project_id actor event active stopped schedule','actions jql')
    ) AS allowed(section,kind,identifier,label,columns,private_columns) LOOP
        projection := format('%L,r.%I','id',spec.identifier);
        IF spec.label IS NOT NULL THEN
            projection := projection || format(',%L,r.%I','name',spec.label);
        END IF;
        SELECT projection || coalesce(string_agg(format(',%L,r.%I',col,col),''),'') INTO projection
        FROM unnest(string_to_array(spec.columns,' ')) col;
        IF spec.kind = 'projects' THEN
            projection := projection || ',''project_id'',r.id,''trashed'',r.deleted_at IS NOT NULL';
        ELSIF spec.kind = 'webhooks' THEN
            projection := projection || ',''host'',substring(r.url from ''^[^:]+://([^/@?#:]+|\[[^]]+\])'')';
        END IF;
        SELECT coalesce(string_agg(format('CASE WHEN OLD.%I IS DISTINCT FROM NEW.%I THEN %L END',
            col,col,CASE col WHEN 'password_hash' THEN 'password' WHEN 'reset_hash' THEN 'passwordLink'
            WHEN 'token_hash' THEN 'provisioning' WHEN 'secret' THEN 'credential' ELSE col END),','),'')
            INTO markers FROM unnest(string_to_array(spec.private_columns,' ')) col;
        EXECUTE format($writer$
            CREATE FUNCTION %I() RETURNS trigger LANGUAGE plpgsql AS $body$
            BEGIN
                IF nullif(current_setting('gidora.origin',true),'') IS NOT NULL THEN
                    PERFORM append_audit(%L,%L,TG_OP,
                        CASE WHEN TG_OP <> 'INSERT' THEN jsonb_build_object(%s) END,
                        CASE WHEN TG_OP <> 'DELETE' THEN jsonb_build_object(%s) END,
                        CASE WHEN TG_OP = 'UPDATE' THEN ARRAY[%s]::text[] END);
                END IF;
                RETURN NULL;
            END;
            $body$
        $writer$, 'audit_' || spec.kind, spec.section, spec.kind,
            replace(projection,'r.','OLD.'), replace(projection,'r.','NEW.'), markers);
        EXECUTE format('CREATE TRIGGER record_change AFTER INSERT OR UPDATE OR DELETE ON %I
                        FOR EACH ROW EXECUTE FUNCTION %I()',spec.kind,'audit_' || spec.kind);
    END LOOP;
END;
$$;
