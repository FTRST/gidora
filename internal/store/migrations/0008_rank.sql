ALTER TABLE issues ADD COLUMN rank bigint;
UPDATE issues SET rank = number::bigint * 1000000000;
ALTER TABLE issues ALTER COLUMN rank SET NOT NULL;
CREATE INDEX issues_rank ON issues (project_id, rank, id);
