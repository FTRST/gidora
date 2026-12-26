-- Small copies of pictures, made when someone first looks at one.
CREATE TABLE attachment_previews (
    attachment_id bigint PRIMARY KEY REFERENCES attachments ON DELETE CASCADE,
    -- All three are NULL if no preview could be made.
    mime_type     text,
    small         bytea,
    large         bytea,
    CHECK (num_nulls(mime_type, small, large) IN (0, 3))
);
ALTER TABLE attachment_previews ALTER COLUMN small SET STORAGE EXTERNAL, ALTER COLUMN large SET STORAGE EXTERNAL;
