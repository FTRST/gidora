-- Sprints sort by this, or by their ID without it. Swapping two exchanges the numbers.
ALTER TABLE sprints ADD COLUMN position bigint;

-- With sprints, leave every finished issue that is in none of them out of the backlog.
ALTER TABLE projects ADD COLUMN backlog_without_finished boolean NOT NULL DEFAULT false;
