ALTER TABLE projects
    -- NULL for projects that were deleted before this was kept.
    ADD COLUMN deleted_by text REFERENCES users,
    -- The former keys that a project in the trash gave up. Restoring brings
    -- back those that are still free.
    ADD COLUMN trashed_keys text[] NOT NULL DEFAULT '{}',
    -- Its import from Jira had not finished. Members must never see it, so it
    -- can't be restored.
    ADD COLUMN import_unfinished boolean NOT NULL DEFAULT false;

-- The records of these imports are gone. Only the end of an import makes the
-- lead a member, and every other project has had its lead as one from the start.
UPDATE projects p SET import_unfinished = true
WHERE p.deleted_at IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM project_members m WHERE m.project_id = p.id AND m.account_id = p.lead_account_id);

CREATE OR REPLACE FUNCTION forget_jira_import() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE projects SET import_unfinished = true
    WHERE id = NEW.id AND EXISTS (SELECT 1 FROM jira_imports WHERE project_id = NEW.id AND state = 'running');
    DELETE FROM jira_imports WHERE project_id = NEW.id;
    RETURN NEW;
END;
$$;
