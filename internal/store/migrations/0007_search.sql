-- Adjacent runs of marked text can be parts of the same word.
-- PostgreSQL builds, analyzes and restores indexes without a search path, so the
-- function brings the one that finds itself.
CREATE FUNCTION issue_plain_text(node jsonb) RETURNS text
LANGUAGE sql IMMUTABLE STRICT SET search_path FROM CURRENT AS $$
    SELECT CASE WHEN node->>'type' = 'text' THEN node->>'text'
        ELSE coalesce((
            SELECT string_agg(issue_plain_text(child), '' ORDER BY n)
            FROM jsonb_array_elements(nullif(node->'content', 'null')) WITH ORDINALITY AS parts(child, n)
        ), '') || ' '
    END
$$;

ALTER TABLE issues ADD COLUMN description_text text
    GENERATED ALWAYS AS (nullif(btrim(issue_plain_text(description)), '')) STORED;

-- Keep punctuation used in literal searches, including %, _ and backslash.
CREATE FUNCTION issue_words(value text) RETURNS text[]
LANGUAGE sql IMMUTABLE STRICT AS $$
    SELECT array_remove(regexp_split_to_array(lower(value), '[[:space:],.!?():;/"]+'), '')
$$;

-- A single long word can exceed the size of a GIN entry.
-- This form of body finds issue_words now, not when an index is built.
CREATE FUNCTION issue_word_prefixes(value text) RETURNS text[]
LANGUAGE sql IMMUTABLE STRICT
RETURN ARRAY(SELECT left(word, 128) FROM unnest(issue_words(value)) word);

CREATE INDEX issues_text ON issues USING gin
    (issue_word_prefixes(summary || ' ' || coalesce(description_text, '')));
CREATE INDEX issues_newest ON issues (created_at DESC, id DESC);
