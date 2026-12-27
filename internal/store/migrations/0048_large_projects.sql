-- Who has each security level of each project, apart from the reporter and the
-- assignee of an issue: what open_levels says for one person, for everyone at once.
-- For one person open_levels is faster. Change both together.
CREATE VIEW level_people AS
    SELECT p.id AS project_id, m.level_id, m.account_id
    FROM projects p JOIN security_levels l ON l.scheme_id = p.security_scheme_id
    JOIN security_members m ON m.level_id = l.id
    WHERE m.account_id IS NOT NULL
    UNION ALL
    SELECT p.id, m.level_id, p.lead_account_id
    FROM projects p JOIN security_levels l ON l.scheme_id = p.security_scheme_id
    JOIN security_members m ON m.level_id = l.id
    WHERE m.holder = 'projectLead'
    UNION ALL
    SELECT p.id, m.level_id, g.account_id
    FROM projects p JOIN security_levels l ON l.scheme_id = p.security_scheme_id
    JOIN security_members m ON m.level_id = l.id
    JOIN group_people g ON g.group_id = m.group_id
    UNION ALL
    SELECT p.id, m.level_id, r.account_id
    FROM projects p JOIN security_levels l ON l.scheme_id = p.security_scheme_id
    JOIN security_members m ON m.level_id = l.id
    JOIN project_roles r ON r.project_id = p.id AND r.role_id = m.role_id;

-- Splitting a text into words takes a thousand times longer than comparing two
-- numbers. Knowing that, PostgreSQL uses the indexes that have the words already.
ALTER FUNCTION issue_words(text) COST 1000;
ALTER FUNCTION issue_word_prefixes(text) COST 1000;
ALTER FUNCTION issue_plain_text(jsonb) COST 1000;
