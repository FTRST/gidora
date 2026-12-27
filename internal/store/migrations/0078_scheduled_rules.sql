ALTER TABLE automation_rules
    DROP CONSTRAINT automation_rules_event_check,
    ADD CHECK (event IN ('created', 'changed', 'moved', 'commented', 'scheduled')),
    ADD COLUMN schedule jsonb,
    ADD COLUMN next_run timestamptz,
    ADD CHECK ((event = 'scheduled') = (schedule IS NOT NULL)),
    ADD CHECK ((event = 'scheduled' AND active) = (next_run IS NOT NULL));

CREATE INDEX automation_due ON automation_rules (next_run) WHERE next_run IS NOT NULL;

-- The 101 matches that justify a limit warning. Check their visibility on read.
ALTER TABLE automation_events ADD COLUMN limited_by bigint[];
ALTER TABLE automation_runs ADD COLUMN limited_by bigint[];
