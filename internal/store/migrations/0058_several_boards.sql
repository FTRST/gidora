-- A project can have several boards. The one with the lowest ID is its first.
CREATE TABLE boards (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id bigint NOT NULL REFERENCES projects ON DELETE CASCADE,
    -- NULL means the name of the project.
    name       text CHECK (name <> ''),
    -- What an administrator chose, as [{"name": "Doing", "statuses": ["2", "7"]}].
    -- NULL means one per status. Statuses that the workflow no longer has are
    -- skipped when reading.
    columns    jsonb,
    -- Limits the cards. It runs with the rights of whoever looks at the board.
    jql        text NOT NULL DEFAULT ''
);
CREATE INDEX boards_project ON boards (project_id, id);

INSERT INTO boards (id, project_id, columns) OVERRIDING SYSTEM VALUE SELECT board_id, id, board_columns FROM projects;
-- Go on where the old numbers ended, so that no address gets another board.
SELECT setval(pg_get_serial_sequence('boards', 'id'), nextval(pg_get_serial_sequence('projects', 'board_id')), false);
ALTER TABLE projects DROP COLUMN board_id, DROP COLUMN board_columns;

-- Every project has a board, however it was made.
CREATE FUNCTION add_first_board() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO boards (project_id) VALUES (NEW.id);
    RETURN NULL;
END $$;
CREATE TRIGGER add_first_board AFTER INSERT ON projects FOR EACH ROW EXECUTE FUNCTION add_first_board();

-- The board on which a sprint was created. NULL means the first one of the project.
ALTER TABLE sprints ADD COLUMN board_id bigint REFERENCES boards ON DELETE SET NULL;
CREATE INDEX sprints_board ON sprints (board_id);
