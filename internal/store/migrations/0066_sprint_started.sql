-- When someone started the sprint. The start date is a plan that people can change.
-- Empty for sprints that were started before this, or came with an import.
ALTER TABLE sprints ADD COLUMN started_at timestamptz;
