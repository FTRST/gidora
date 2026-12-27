-- The most bytes that the complete files of the project may use together. NULL
-- leaves it to the server's default.
ALTER TABLE projects ADD COLUMN file_limit bigint CHECK (file_limit >= 0);

-- One row: the limit for projects without their own. NULL means no limit.
CREATE TABLE file_settings (
    one           boolean PRIMARY KEY DEFAULT true CHECK (one),
    project_limit bigint CHECK (project_limit >= 0)
);
INSERT INTO file_settings DEFAULT VALUES;
