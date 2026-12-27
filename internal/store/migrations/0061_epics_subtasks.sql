-- Epics are above other issues, and sub-tasks below. The level never changes.
ALTER TABLE issue_types ADD COLUMN level smallint NOT NULL DEFAULT 0 CHECK (level IN (-1, 0, 1));

-- What projects offer stays as it is. They get a scheme of their own, and new
-- projects use the first one, which has epics and sub-tasks from now on.
DO $$
DECLARE
    title text := 'Without epics and sub-tasks';
    copy  bigint;
BEGIN
    IF EXISTS (SELECT 1 FROM projects WHERE issue_type_scheme_id = 1) THEN
        FOR n IN 2 .. (SELECT count(*) + 1 FROM issue_type_schemes) LOOP
            EXIT WHEN NOT EXISTS (SELECT 1 FROM issue_type_schemes WHERE lower(name) = lower(title));
            title := 'Without epics and sub-tasks ' || n;
        END LOOP;
        INSERT INTO issue_type_schemes (name) VALUES (title) RETURNING id INTO copy;
        INSERT INTO issue_type_scheme_items (scheme_id, type_id, position)
            SELECT copy, type_id, position FROM issue_type_scheme_items WHERE scheme_id = 1;
        UPDATE issue_type_schemes SET default_type_id = (SELECT default_type_id FROM issue_type_schemes WHERE id = 1) WHERE id = copy;
        UPDATE projects SET issue_type_scheme_id = copy WHERE issue_type_scheme_id = 1;
    END IF;
END $$;

-- An administrator may have used these names already.
INSERT INTO issue_types (id, name, description, icon, level)
SELECT new.id, (
        SELECT CASE n WHEN 1 THEN new.name ELSE new.name || ' ' || n END
        FROM generate_series(1, (SELECT count(*) + 1 FROM issue_types)) n
        WHERE NOT EXISTS (SELECT 1 FROM issue_types t WHERE lower(t.name) = lower(CASE n WHEN 1 THEN new.name ELSE new.name || ' ' || n END))
        ORDER BY n LIMIT 1
    ), new.description, new.icon, new.level
FROM (VALUES
    (4, 'Epic', 'A big goal that other issues work towards.', 6, 1),
    (5, 'Sub-task', 'A step of another issue.', 13, -1)
) AS new (id, name, description, icon, level);

INSERT INTO issue_type_scheme_items (scheme_id, type_id, position)
SELECT 1, t.id, t.id - 3 + (SELECT coalesce(max(position), 0) FROM issue_type_scheme_items WHERE scheme_id = 1)
FROM issue_types t WHERE t.id IN (4, 5);

-- The epic of an issue, or the issue that a sub-task belongs to. The server checks the levels.
ALTER TABLE issues ADD COLUMN parent_id bigint REFERENCES issues ON DELETE SET NULL CHECK (parent_id <> id);
CREATE INDEX issues_parent ON issues (parent_id) WHERE parent_id IS NOT NULL;

-- A sub-task is always where its parent is: in the same sprint, the backlog or on the board.
CREATE FUNCTION follow_parent() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.parent_id IS NOT NULL AND EXISTS (SELECT 1 FROM issue_types WHERE id = NEW.type_id AND level = -1) THEN
        SELECT sprint_id, in_backlog INTO NEW.sprint_id, NEW.in_backlog FROM issues WHERE id = NEW.parent_id;
    ELSIF NEW.in_backlog AND TG_OP = 'UPDATE' AND OLD.parent_id IS NOT NULL THEN
        -- On its own again, only an issue that is to do can stay in the backlog.
        NEW.in_backlog := EXISTS (SELECT 1 FROM statuses WHERE id = NEW.status_id AND category = 'new');
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER follow_parent BEFORE INSERT OR UPDATE OF parent_id, type_id, sprint_id, in_backlog ON issues
    FOR EACH ROW EXECUTE FUNCTION follow_parent();

CREATE FUNCTION bring_subtasks() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE issues SET sprint_id = NEW.sprint_id, in_backlog = NEW.in_backlog
    WHERE parent_id = NEW.id AND type_id IN (SELECT id FROM issue_types WHERE level = -1);
    RETURN NULL;
END $$;
CREATE TRIGGER bring_subtasks AFTER UPDATE OF sprint_id, in_backlog ON issues
    FOR EACH ROW WHEN (OLD.sprint_id IS DISTINCT FROM NEW.sprint_id OR OLD.in_backlog <> NEW.in_backlog)
    EXECUTE FUNCTION bring_subtasks();
