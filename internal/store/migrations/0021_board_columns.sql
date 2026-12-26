-- The columns that a project's administrators chose, as
-- [{"name": "Doing", "statuses": ["2", "7"]}]. NULL means one per status.
-- A status that the workflow no longer has is skipped when reading.
ALTER TABLE projects ADD COLUMN board_columns jsonb;
