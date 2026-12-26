CREATE TABLE custom_fields (
    id          bigint GENERATED ALWAYS AS IDENTITY (START WITH 10001) PRIMARY KEY,
    name        text NOT NULL CHECK (length(name) BETWEEN 1 AND 255),
    description text NOT NULL DEFAULT '',
    kind        text NOT NULL,
    trashed     boolean NOT NULL DEFAULT false
);

CREATE TABLE custom_options (
    id       bigint GENERATED ALWAYS AS IDENTITY (START WITH 10001) PRIMARY KEY,
    field_id bigint NOT NULL REFERENCES custom_fields ON DELETE CASCADE,
    value    text NOT NULL CHECK (length(value) BETWEEN 1 AND 255),
    folded   text GENERATED ALWAYS AS (lower(value)) STORED,
    position integer NOT NULL,
    disabled boolean NOT NULL DEFAULT false,
    UNIQUE (field_id, id),
    UNIQUE (field_id, folded) DEFERRABLE INITIALLY IMMEDIATE
);

CREATE TABLE custom_values (
    issue_id   bigint NOT NULL REFERENCES issues ON DELETE CASCADE,
    field_id   bigint NOT NULL REFERENCES custom_fields ON DELETE CASCADE,
    position   integer NOT NULL,
    short_text text CHECK (length(short_text) <= 255),
    amount     numeric,
    day        date,
    option_id  bigint,
    account_id text REFERENCES users,
    document   jsonb,
    PRIMARY KEY (issue_id, field_id, position),
    FOREIGN KEY (field_id, option_id) REFERENCES custom_options (field_id, id) DEFERRABLE INITIALLY DEFERRED,
    CHECK (num_nonnulls(short_text, amount, day, option_id, account_id, document) = 1)
);

CREATE INDEX custom_text ON custom_values (field_id, short_text, issue_id) WHERE short_text IS NOT NULL;
CREATE INDEX custom_number ON custom_values (field_id, amount, issue_id) WHERE amount IS NOT NULL;
CREATE INDEX custom_date ON custom_values (field_id, day, issue_id) WHERE day IS NOT NULL;
CREATE INDEX custom_choice ON custom_values (field_id, option_id, issue_id) WHERE option_id IS NOT NULL;
CREATE INDEX custom_person ON custom_values (field_id, account_id, issue_id) WHERE account_id IS NOT NULL;
CREATE INDEX custom_document ON custom_values USING gin (issue_word_prefixes(issue_plain_text(document))) WHERE document IS NOT NULL;
