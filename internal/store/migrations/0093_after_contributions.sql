-- The administration log also names the priority scheme of a project.
SELECT audit_table('projects','projects','id','name','key lead_account_id workflow_id workflow_scheme_id permission_scheme_id security_scheme_id issue_type_scheme_id notification_scheme_id type_screen_scheme_id priority_scheme_id archived_at file_limit','description url');
-- What programs keep with an archived issue stays as it is, like the rest of it. This
-- looks once at all rows of a statement, because one request can write 100,000.
CREATE FUNCTION keep_archived_properties() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM refuse_archived(VARIADIC ARRAY(SELECT DISTINCT issue_id FROM changed));
    RETURN NULL;
END $$;
CREATE TRIGGER keep_archived_insert AFTER INSERT ON issue_properties REFERENCING NEW TABLE AS changed
    FOR EACH STATEMENT EXECUTE FUNCTION keep_archived_properties();
CREATE TRIGGER keep_archived_update AFTER UPDATE ON issue_properties REFERENCING NEW TABLE AS changed
    FOR EACH STATEMENT EXECUTE FUNCTION keep_archived_properties();
CREATE TRIGGER keep_archived_delete AFTER DELETE ON issue_properties REFERENCING OLD TABLE AS changed
    FOR EACH STATEMENT EXECUTE FUNCTION keep_archived_properties();
