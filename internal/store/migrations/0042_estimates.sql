-- The number field with a project's estimates. Without a foreign key, because
-- deleting a field would then lock projects after the screen revision, and every
-- save locks them the other way round. IDs are never used again, so one that is
-- left over finds nothing.
ALTER TABLE projects ADD COLUMN estimate_field_id bigint;
