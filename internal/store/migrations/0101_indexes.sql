-- Deleting a row makes PostgreSQL look for the rows that point to it. These
-- links had no index that it can use, so each deleted issue, comment or file read a
-- whole table.
CREATE INDEX worklogs_issue_all ON worklogs (issue_id, deleted, started, id);
DROP INDEX worklogs_issue;
ALTER INDEX worklogs_issue_all RENAME TO worklogs_issue;
CREATE INDEX notifications_about_comment ON notifications (comment_id) WHERE comment_id IS NOT NULL;
DROP INDEX notifications_edited;
CREATE INDEX attachments_storage_key ON attachments (storage_key) WHERE storage_key IS NOT NULL;
CREATE INDEX attachment_objects_attachment ON attachment_objects (attachment_id) WHERE attachment_id IS NOT NULL;

-- For "reporter = currentUser()".
CREATE INDEX issues_reporter ON issues (reporter_account_id);
