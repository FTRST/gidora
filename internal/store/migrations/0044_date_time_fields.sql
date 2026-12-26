-- A moment, whatever time zone it was entered in. Adding an empty column doesn't
-- rewrite the table. The check and the index each read it once.
ALTER TABLE custom_values ADD COLUMN moment timestamptz;

ALTER TABLE custom_values DROP CONSTRAINT custom_values_check;
ALTER TABLE custom_values ADD CONSTRAINT custom_values_check
    CHECK (num_nonnulls(short_text, amount, day, moment, option_id, account_id, document) = 1);

CREATE INDEX custom_moment ON custom_values (field_id, moment, issue_id) WHERE moment IS NOT NULL;
