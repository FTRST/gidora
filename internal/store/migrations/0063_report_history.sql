-- Which category each status had, and since when. Reports about the past need
-- it, also for a status that was deleted since. So there is no foreign key.
CREATE TABLE status_categories (
    status_id integer NOT NULL,
    since     timestamptz NOT NULL,
    category  status_category NOT NULL,
    PRIMARY KEY (status_id, since)
);
-- Earlier changes are unknown.
INSERT INTO status_categories SELECT id, '-infinity', category FROM statuses;

-- A trigger, because the workflow editor isn't the only one that writes statuses.
CREATE FUNCTION keep_status_category() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO status_categories VALUES (NEW.id, CASE TG_OP WHEN 'INSERT' THEN '-infinity' ELSE clock_timestamp() END, NEW.category);
    RETURN NULL;
END $$;
CREATE TRIGGER keep_new_category AFTER INSERT ON statuses FOR EACH ROW EXECUTE FUNCTION keep_status_category();
CREATE TRIGGER keep_changed_category AFTER UPDATE OF category ON statuses
    FOR EACH ROW WHEN (NEW.category <> OLD.category) EXECUTE FUNCTION keep_status_category();

-- Finds the issues that were ever in a sprint.
CREATE INDEX issue_changes_sprint ON issue_changes (issue_id) WHERE items @> '[{"field": "sprint"}]';
