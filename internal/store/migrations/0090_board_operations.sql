-- Remember the source of a copy. Neither the board nor its query depends on it.
CREATE TABLE board_sources (
    board_id bigint PRIMARY KEY REFERENCES boards ON DELETE CASCADE,
    filter_id bigint NOT NULL REFERENCES filters ON DELETE CASCADE
);
CREATE INDEX board_sources_filter ON board_sources(filter_id);

CREATE TABLE board_quick_filters (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    board_id bigint NOT NULL REFERENCES boards ON DELETE CASCADE,
    name text NOT NULL CHECK (name <> ''),
    jql text NOT NULL CHECK (jql <> ''),
    description text NOT NULL DEFAULT '',
    position integer NOT NULL CHECK (position BETWEEN 0 AND 19),
    UNIQUE (board_id, position) DEFERRABLE INITIALLY DEFERRED
);

SELECT audit_table('projects','board_sources','board_id',NULL,'','filter_id');
SELECT audit_table('projects','board_quick_filters','id','name','board_id position','jql description');
