-- The most bytes that the complete files of the project may use together. NULL
-- leaves it to the server's default.
ALTER TABLE projects ADD COLUMN file_limit bigint CHECK (file_limit >= 0);

-- One row: the limit for projects without their own. NULL means no limit.
CREATE TABLE file_settings (
    one           boolean PRIMARY KEY DEFAULT true CHECK (one),
    project_limit bigint CHECK (project_limit >= 0)
);
INSERT INTO file_settings DEFAULT VALUES;

-- The limits are administrative settings and appear in the administration log.
SELECT audit_table('settings','file_settings','one',NULL,'project_limit','');
SELECT audit_table('projects','projects','id','name','key lead_account_id workflow_id workflow_scheme_id permission_scheme_id security_scheme_id issue_type_scheme_id notification_scheme_id type_screen_scheme_id archived_at file_limit','description url');
