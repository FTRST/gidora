-- A comment with a visibility is for its author and for those with this role
-- or in this group. When the role or group is deleted the visibility stays, so
-- that only the author is left and nobody new can read it.
ALTER TABLE comments
    ADD COLUMN visibility text CHECK (visibility IN ('role', 'group')),
    ADD COLUMN role_id bigint REFERENCES roles ON DELETE SET NULL,
    ADD COLUMN group_id uuid REFERENCES groups ON DELETE SET NULL,
    ADD CHECK (role_id IS NULL OR visibility IS NOT DISTINCT FROM 'role'),
    ADD CHECK (group_id IS NULL OR visibility IS NOT DISTINCT FROM 'group');
CREATE INDEX comments_role ON comments (role_id) WHERE role_id IS NOT NULL;
CREATE INDEX comments_group ON comments (group_id) WHERE group_id IS NOT NULL;
