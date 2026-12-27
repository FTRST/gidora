-- Every object in storage and the file that it was made for. A file's row
-- names its object in attachments.storage_key once it has moved. When the file
-- goes, the object stays here without one, and the server deletes it some days
-- later. A row whose move stopped halfway is the same: its file never names it.
CREATE TABLE attachment_objects (
    key           text PRIMARY KEY,
    -- The file the object was made for. It becomes NULL when the file goes.
    attachment_id bigint REFERENCES attachments ON DELETE SET NULL,
    size          bigint NOT NULL,
    content_type  text NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    -- When the object was left without its file. NULL while a file uses it or
    -- a move may still finish.
    orphaned_at   timestamptz,
    CHECK ((attachment_id IS NULL) = (orphaned_at IS NOT NULL))
);
-- Where a file is: the object that holds it, or NULL while its pieces are in
-- the database.
ALTER TABLE attachments ADD COLUMN storage_key text REFERENCES attachment_objects (key);
CREATE INDEX attachments_to_move ON attachments (created_at, id)
    WHERE created_at IS NOT NULL AND storage_key IS NULL;
CREATE UNIQUE INDEX attachment_objects_file ON attachment_objects (attachment_id)
    WHERE orphaned_at IS NULL;
CREATE INDEX attachment_objects_orphaned ON attachment_objects (orphaned_at)
    WHERE orphaned_at IS NOT NULL;

-- Deleting a file, also through its issue or project, leaves its object
-- without one. The server deletes the object later, outside any request.
CREATE FUNCTION orphan_attachment_object() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE attachment_objects SET attachment_id = NULL, orphaned_at = clock_timestamp()
        WHERE attachment_id = OLD.id;
    RETURN OLD;
END;
$$;
CREATE TRIGGER attachments_orphan_object BEFORE DELETE ON attachments
    FOR EACH ROW EXECUTE FUNCTION orphan_attachment_object();
