CREATE INDEX custom_short_words ON custom_values USING gin (issue_word_prefixes(short_text))
    WHERE short_text IS NOT NULL;
