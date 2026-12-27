ALTER TABLE issues ADD COLUMN original_estimate bigint CHECK (original_estimate >= 0),
    ADD COLUMN remaining_estimate bigint CHECK (remaining_estimate >= 0);

CREATE TABLE worklogs (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    issue_id bigint NOT NULL REFERENCES issues ON DELETE CASCADE,
    author_account_id text NOT NULL REFERENCES users,
    editor text NOT NULL REFERENCES users,
    started timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    seconds bigint NOT NULL CHECK (seconds >= 0),
    body jsonb,
    visibility text CHECK (visibility IN ('role', 'group')),
    role_id bigint REFERENCES roles ON DELETE SET NULL,
    group_id uuid REFERENCES groups ON DELETE SET NULL,
    deleted boolean NOT NULL DEFAULT false
);
CREATE INDEX worklogs_issue ON worklogs (issue_id, started, id) WHERE NOT deleted;
CREATE INDEX worklogs_changes ON worklogs (deleted, updated_at, id);
CREATE INDEX worklogs_role ON worklogs (role_id) WHERE role_id IS NOT NULL;
CREATE INDEX worklogs_group ON worklogs (group_id) WHERE group_id IS NOT NULL;

INSERT INTO permission_grants (scheme_id, permission, holder, role_id, group_id, account_id, field_id)
SELECT scheme_id, target, holder, role_id, group_id, account_id, field_id
FROM permission_grants JOIN (VALUES
    ('ADD_COMMENTS','WORK_ON_ISSUES'),
    ('EDIT_OWN_COMMENTS','EDIT_OWN_WORKLOGS'),
    ('DELETE_OWN_COMMENTS','DELETE_OWN_WORKLOGS'),
    ('DELETE_ALL_COMMENTS','EDIT_ALL_WORKLOGS'),
    ('DELETE_ALL_COMMENTS','DELETE_ALL_WORKLOGS')
) AS copy(source, target) ON permission = source ORDER BY id, target;

UPDATE screens SET fields = fields || '[{"key":"timetracking","create":true,"edit":true,"page":true,"required":false}]'::jsonb WHERE id = 1;

ALTER TABLE webhook_events ADD COLUMN worklog_id bigint;
ALTER TABLE webhook_deliveries ADD COLUMN worklog_id bigint;
