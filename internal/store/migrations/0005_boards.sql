-- Each project gets one board, including projects that already have issues.
ALTER TABLE projects ADD COLUMN board_id bigint GENERATED ALWAYS AS IDENTITY UNIQUE;
