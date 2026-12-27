-- Bind the operator now. The extension's schema need not be on search_path.
-- A SQL RETURN expression can be inlined for an index lookup.
LOCK TABLE users IN ACCESS EXCLUSIVE MODE;
DO $$
DECLARE
    ext name;
BEGIN
    IF EXISTS (SELECT FROM users GROUP BY lower(email) HAVING count(*) > 1) THEN
        RAISE EXCEPTION 'users contains duplicate email addresses ignoring case';
    END IF;
    SELECT n.nspname INTO ext FROM pg_extension e JOIN pg_namespace n ON n.oid = e.extnamespace
        WHERE e.extname = 'citext';
    IF ext IS NULL THEN
        CREATE DOMAIN email_address AS text;
        EXECUTE 'CREATE FUNCTION email_matches(email_address, text) RETURNS boolean
            LANGUAGE sql IMMUTABLE PARALLEL SAFE RETURN $1::text = lower($2)';
    ELSE
        EXECUTE format('CREATE DOMAIN email_address AS %I.citext', ext);
        EXECUTE format('CREATE FUNCTION email_matches(email_address, text) RETURNS boolean
            LANGUAGE sql IMMUTABLE PARALLEL SAFE
            RETURN $1::%1$I.citext OPERATOR(%1$I.=) $2::%1$I.citext', ext);
    END IF;
END;
$$;

CREATE FUNCTION lowercase_email() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.email := lower(NEW.email::text);
    RETURN NEW;
END;
$$;

DROP INDEX users_email;
ALTER TABLE users ALTER COLUMN email TYPE email_address USING lower(email),
    ADD CHECK (email::text COLLATE "C" = lower(email::text));
CREATE UNIQUE INDEX users_email ON users (email);
CREATE TRIGGER lowercase_email BEFORE INSERT OR UPDATE OF email ON users
    FOR EACH ROW EXECUTE FUNCTION lowercase_email();

-- A provider may use an identifier instead of an address.
CREATE FUNCTION lowercase_scim_address() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF strpos(NEW.user_name, '@') > 0 THEN
        NEW.user_name := lower(NEW.user_name);
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER lowercase_email BEFORE INSERT OR UPDATE OF user_name ON scim_users
    FOR EACH ROW EXECUTE FUNCTION lowercase_scim_address();
UPDATE scim_users SET user_name = lower(user_name) WHERE strpos(user_name, '@') > 0;
ALTER TABLE scim_users ADD CHECK (strpos(user_name, '@') = 0 OR user_name COLLATE "C" = lower(user_name));

CREATE FUNCTION lowercase_jira_people(people jsonb) RETURNS jsonb LANGUAGE sql IMMUTABLE
BEGIN ATOMIC
    SELECT coalesce(jsonb_object_agg(key, CASE WHEN jsonb_typeof(value->'EmailAddress') = 'string'
        THEN jsonb_set(value, '{EmailAddress}', to_jsonb(lower(value->>'EmailAddress')))
        ELSE value END), people)
    FROM jsonb_each(CASE WHEN jsonb_typeof(people) = 'object' THEN people ELSE '{}' END);
END;

CREATE FUNCTION lowercase_jira_addresses() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.people := lowercase_jira_people(NEW.people);
    RETURN NEW;
END;
$$;
ALTER TABLE jira_run ALTER COLUMN email TYPE email_address USING lower(email),
    ADD CHECK (email::text COLLATE "C" = lower(email::text));
CREATE TRIGGER lowercase_email BEFORE INSERT OR UPDATE OF email ON jira_run
    FOR EACH ROW EXECUTE FUNCTION lowercase_email();
UPDATE jira_run SET people = lowercase_jira_people(people);
CREATE TRIGGER lowercase_people BEFORE INSERT OR UPDATE OF people ON jira_run
    FOR EACH ROW EXECUTE FUNCTION lowercase_jira_addresses();
ALTER TABLE jira_run ADD CHECK (people = lowercase_jira_people(people));

-- Only demo installations have this set of reset markers.
DO $$
BEGIN
    IF to_regclass('demo_accounts') IS NOT NULL THEN
        DELETE FROM demo_accounts a USING demo_accounts b
            WHERE lower(a.email) = lower(b.email) AND a.email > b.email;
        ALTER TABLE demo_accounts ALTER COLUMN email TYPE email_address USING lower(email),
            ADD CHECK (email::text COLLATE "C" = lower(email::text));
        CREATE TRIGGER lowercase_email BEFORE INSERT OR UPDATE OF email ON demo_accounts
            FOR EACH ROW EXECUTE FUNCTION lowercase_email();
    END IF;
END;
$$;
