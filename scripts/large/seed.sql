-- Fills an empty database for scripts/large. :total is the number of issues in the
-- large project. Everything follows from hashes of row numbers, so that two runs
-- give the same content.
CREATE FUNCTION pg_temp.r(n bigint, salt integer) RETURNS double precision
LANGUAGE sql IMMUTABLE AS 'SELECT (hashint8extended(n, salt) & 1048575) / 1048576.0';

-- 500 more people. The first 300 are engineers, and 20 of all have left.
INSERT INTO users (email, display_name, password_hash, active, email_notifications)
SELECT 'person' || n || '@example.com', 'Person ' || n, '', n % 25 <> 0, false FROM generate_series(1, 500) n;
UPDATE users SET email_notifications = false;
CREATE TEMP TABLE people AS
SELECT row_number() OVER (ORDER BY CASE split_part(email, '@', 1) WHEN 'ada' THEN 0 WHEN 'mei' THEN 1 WHEN 'noam' THEN 2
	ELSE 2 + substr(split_part(email, '@', 1), 7)::integer END) - 1 AS n, account_id, active FROM users;
CREATE UNIQUE INDEX ON people (n);

INSERT INTO groups (name) VALUES ('Engineering'), ('Support'), ('Managers');
INSERT INTO group_members (group_id, account_id)
SELECT g.id, p.account_id FROM groups g JOIN people p ON CASE g.name
	WHEN 'Engineering' THEN p.n = 1 OR p.n BETWEEN 3 AND 302 WHEN 'Support' THEN p.n BETWEEN 300 AND 400 WHEN 'Managers' THEN p.n BETWEEN 290 AND 309 END;

-- LARGE has a board without sprints. PLAN has sprints and a fifth of the issues.
CREATE TEMP TABLE size AS
SELECT 0 AS place, 'LARGE' AS key, 'Large project' AS name, :total AS issues
UNION ALL SELECT 1, 'PLAN', 'Planned project', :total / 5
UNION ALL SELECT n + 1, 'SMALL' || n, 'Small project ' || n, 200 FROM generate_series(1, 30) n;
INSERT INTO projects (key, name, lead_account_id, last_issue_number)
SELECT s.key, s.name, p.account_id, s.issues FROM size s JOIN people p ON p.n = 3 + s.place ORDER BY s.place;
INSERT INTO project_members (project_id, account_id, role_id) SELECT id, lead_account_id, 1 FROM projects;
INSERT INTO project_groups (project_id, group_id, role_id)
SELECT p.id, g.id, CASE g.name WHEN 'Support' THEN 3 WHEN 'Managers' THEN 1 ELSE 2 END
FROM projects p CROSS JOIN groups g WHERE g.built_in IS NULL;
INSERT INTO project_members (project_id, account_id, role_id)
SELECT p.id, m.account_id, CASE WHEN m.n = 2 THEN 3 ELSE 2 END FROM projects p JOIN people m
	ON m.n BETWEEN 400 AND 440 OR m.n = 2 AND p.key IN ('LARGE', 'PLAN', 'SMALL1')
ON CONFLICT DO NOTHING;
-- The default scheme with grants of every other kind.
INSERT INTO permission_grants (scheme_id, permission, holder) VALUES
	(1, 'BROWSE_PROJECTS', 'projectLead'), (1, 'EDIT_ISSUES', 'reporter'), (1, 'TRANSITION_ISSUES', 'assignee');
INSERT INTO permission_grants (scheme_id, permission, holder, group_id)
SELECT 1, 'MANAGE_WATCHERS', 'group', id FROM groups WHERE name = 'Managers';

INSERT INTO security_schemes (name) VALUES ('Large');
INSERT INTO security_levels (scheme_id, name) SELECT s.id, l FROM security_schemes s, unnest(ARRAY['Team', 'Administrators', 'People on it']) l;
INSERT INTO security_members (level_id, holder, group_id) SELECT l.id, 'group', g.id FROM security_levels l, groups g WHERE l.name = 'Team' AND g.name = 'Engineering';
INSERT INTO security_members (level_id, holder, role_id) SELECT id, 'projectRole', 1 FROM security_levels;
INSERT INTO security_members (level_id, holder) SELECT id, h FROM security_levels, unnest(ARRAY['reporter', 'assignee']) h WHERE name = 'People on it';
UPDATE projects SET security_scheme_id = (SELECT id FROM security_schemes) WHERE key IN ('LARGE', 'PLAN');

INSERT INTO statuses (name, category, position) VALUES
	('Ready', 'new', 4), ('Review', 'indeterminate', 5), ('Testing', 'indeterminate', 6), ('Rejected', 'done', 7), ('Obsolete', 'indeterminate', 8);
INSERT INTO workflows (name, transitions)
SELECT 'Large', '[{"id":"0","name":"Create","type":"INITIAL","toStatusReference":"1"}]'::jsonb ||
	jsonb_agg(jsonb_build_object('id', id::text, 'name', name, 'type', 'GLOBAL', 'toStatusReference', id::text) ORDER BY position) FROM statuses;
INSERT INTO workflow_statuses SELECT w.id, s.id, s.position FROM workflows w, statuses s WHERE w.name = 'Large';
UPDATE projects SET workflow_scheme_id = (SELECT simple_scheme(id) FROM workflows WHERE name = 'Large') WHERE key IN ('LARGE', 'PLAN');

INSERT INTO sprints (project_id, name, state, start_at, end_at, completed_at)
SELECT p.id, 'Sprint ' || n, (CASE WHEN n <= 60 THEN 'closed' WHEN n = 61 THEN 'active' ELSE 'future' END)::sprint_state,
	now() + (n - 62) * interval '14 days', now() + (n - 61) * interval '14 days', CASE WHEN n <= 60 THEN now() + (n - 61) * interval '14 days' END
FROM projects p, generate_series(1, 64) n WHERE p.key = 'PLAN' ORDER BY n;

-- Made-up words, some of them far more frequent than others: "invoice" is in nearly
-- every issue, "customer" in every second and "zeppelin" in one of 200.
CREATE TEMP TABLE words AS SELECT n, CASE n WHEN 1 THEN 'invoice' WHEN 2 THEN 'customer' WHEN 2500 THEN 'zeppelin' ELSE
	substr('bcdfghjklmnprstvw', 1 + n % 17, 1) || substr('aeiou', 1 + n / 17 % 5, 1) || substr('bcdfghjklmnprstvw', 1 + n / 85 % 17, 1)
	|| substr('aeiou', 1 + n / 1445 % 5, 1) || substr('lnrst', 1 + n % 5, 1) END AS word FROM generate_series(1, 3000) n;
CREATE UNIQUE INDEX ON words (n);
CREATE TEMP TABLE sentences AS SELECT s, string_agg(w.word, ' ' ORDER BY k) AS text
FROM generate_series(1, 30000) s, generate_series(1, 12) k JOIN words w ON true
WHERE w.n = 1 + floor(3000 * power(pg_temp.r(s * 100 + k, 1), 3)) GROUP BY s;
CREATE UNIQUE INDEX ON sentences (s);

-- One in three is in the backlog of LARGE. A fifth of all is Obsolete.
CREATE TEMP TABLE places AS
SELECT row_number() OVER (ORDER BY s.place, n) AS x, p.id AS project_id, s.key, n FROM size s JOIN projects p ON p.key = s.key, generate_series(1, s.issues) n;
ANALYZE people; ANALYZE sentences; ANALYZE places;
INSERT INTO issues (project_id, number, type_id, status_id, priority_id, summary, description, assignee_account_id, reporter_account_id,
	labels, due_date, created_at, updated_at, rank, in_backlog, level_id, sprint_id)
SELECT o.project_id, o.n, 1 + x % 3, st.status_id, 1 + floor(pg_temp.r(x, 3) * 5)::integer, b.text,
	jsonb_build_object('type', 'doc', 'version', 1, 'content', jsonb_build_array(
		jsonb_build_object('type', 'paragraph', 'content', jsonb_build_array(jsonb_build_object('type', 'text', 'text', c.text))),
		jsonb_build_object('type', 'paragraph', 'content', jsonb_build_array(jsonb_build_object('type', 'text', 'text', d.text))))),
	a.account_id, q.account_id, ARRAY(SELECT DISTINCT 'label-' || floor(400 * power(pg_temp.r(x * 10 + k, 4), 2)) FROM generate_series(1, x % 4) k),
	CASE WHEN x % 3 = 0 THEN current_date + (pg_temp.r(x, 5) * 400)::integer - 300 END,
	now() - (1 - o.n / (o.last + 1.0)) * interval '3 years', now() - pg_temp.r(x, 6) * (1 - o.n / (o.last + 1.0)) * interval '3 years',
	o.n * 1000000000::bigint, o.key <> 'PLAN' AND s.category = 'new' AND pg_temp.r(x, 7) < 0.8,
	CASE WHEN o.key IN ('LARGE', 'PLAN') THEN (SELECT l.id FROM security_levels l WHERE l.name = CASE
		WHEN pg_temp.r(x, 8) < 0.75 THEN 'Team' WHEN pg_temp.r(x, 8) < 0.85 THEN 'Administrators' WHEN pg_temp.r(x, 8) < 0.95 THEN 'People on it' END) END,
	CASE WHEN o.key = 'PLAN' AND o.n % 10 = 0 THEN (SELECT id FROM sprints WHERE name = CASE WHEN o.n % 50 = 0 THEN 'Sprint 62' ELSE 'Sprint 61' END) END
FROM (SELECT p.*, max(n) OVER (PARTITION BY project_id) AS last FROM places p) o
CROSS JOIN LATERAL (SELECT CASE WHEN key IN ('LARGE', 'PLAN')
	THEN (SELECT id FROM statuses WHERE position = CASE WHEN pg_temp.r(x, 2) < 0.2 THEN 8 ELSE 1 + floor(7 * (pg_temp.r(x, 2) - 0.2) / 0.8) END)
	ELSE 1 + (x % 3)::integer END AS status_id) st
JOIN statuses s ON s.id = st.status_id
JOIN sentences b ON b.s = 1 + floor(30000 * pg_temp.r(x, 9))
JOIN sentences c ON c.s = 1 + floor(30000 * pg_temp.r(x, 10))
JOIN sentences d ON d.s = 1 + floor(30000 * pg_temp.r(x, 11))
JOIN people q ON q.n = 1 + floor(440 * pg_temp.r(x, 12))
LEFT JOIN people a ON x % 5 <> 0 AND a.n = 1 + floor(440 * pg_temp.r(x, 13))
ORDER BY x;

CREATE TEMP TABLE made AS SELECT i.id, row_number() OVER (ORDER BY i.id) AS x, i.project_id, i.number, p.key, s.category
FROM issues i JOIN projects p ON p.id = i.project_id JOIN statuses s ON s.id = i.status_id;
CREATE UNIQUE INDEX ON made (x);
ANALYZE made;
INSERT INTO issue_resolutions SELECT id, 1 FROM made WHERE category = 'done';
INSERT INTO sprint_issues SELECT m.id, s.id, m.category = 'done' FROM made m JOIN sprints s ON s.project_id = m.project_id
	AND s.name = 'Sprint ' || 1 + floor(60 * pg_temp.r(m.x, 14)) WHERE m.number % 2 = 1;

-- One to five watchers for most, and 50 for one in a hundred.
INSERT INTO issue_watchers SELECT m.id, p.account_id, pg_temp.r(m.x * 100 + k, 15) < 0.95
FROM made m, generate_series(1, CASE WHEN m.x % 100 = 0 THEN 50 ELSE m.x % 6 END) k
JOIN people p ON true WHERE p.n = 1 + floor(500 * pg_temp.r(m.x * 100 + k, 16)) ON CONFLICT DO NOTHING;

INSERT INTO comments (issue_id, author_account_id, body, created_at, visibility, role_id, group_id)
SELECT m.id, p.account_id, jsonb_build_object('type', 'doc', 'version', 1, 'content', jsonb_build_array(
		jsonb_build_object('type', 'paragraph', 'content', jsonb_build_array(jsonb_build_object('type', 'text', 'text', s.text))))),
	now() - pg_temp.r(m.x * 100 + k, 17) * interval '1 year', v.kind, CASE WHEN v.kind = 'role' THEN 1 END,
	CASE WHEN v.kind = 'group' THEN (SELECT id FROM groups WHERE name = 'Engineering') END
FROM made m, generate_series(1, CASE WHEN m.x % 200 = 0 THEN 200 ELSE m.x % 5 END) k
JOIN people p ON true JOIN sentences s ON true
CROSS JOIN LATERAL (SELECT CASE WHEN pg_temp.r(m.x * 100 + k, 18) < 0.1 THEN 'role' WHEN pg_temp.r(m.x * 100 + k, 18) < 0.2 THEN 'group' END AS kind) v
WHERE p.n = 1 + floor(440 * pg_temp.r(m.x * 100 + k, 19)) AND s.s = 1 + floor(30000 * pg_temp.r(m.x * 100 + k, 20));
INSERT INTO issue_changes (issue_id, author_account_id, created_at, items)
SELECT m.id, p.account_id, now() - pg_temp.r(m.x * 100 + k, 21) * interval '1 year', '[{"field":"summary","fromString":"Before","toString":"After"}]'
FROM made m, generate_series(1, CASE WHEN m.x % 200 = 0 THEN 300 ELSE m.x % 5 END) k JOIN people p ON true
WHERE p.n = 1 + floor(440 * pg_temp.r(m.x * 100 + k, 22));
INSERT INTO attachments (issue_id, author_account_id, filename, mime_type, size, created_at)
SELECT m.id, p.account_id, 'notes.txt', 'text/plain', 1, now() FROM made m, generate_series(1, 2) k JOIN people p ON p.n = k WHERE m.x % 10 = 0;
-- About 30 a day in the 90 days that they are kept.
INSERT INTO notifications (recipient, issue_id, kind, actor, comment_id, email_at, created_at)
SELECT p.account_id, c.issue_id, 'comment', c.author_account_id, c.id, NULL, now() - pg_temp.r(c.id, 25) * interval '89 days' FROM comments c JOIN people p ON p.n < 3
WHERE c.id % 150 = 0 AND c.author_account_id <> p.account_id;

-- 27 fields, three of each kind. A choice field has 50 choices.
INSERT INTO custom_fields (name, kind) SELECT initcap(kind) || ' ' || n, kind FROM generate_series(1, 3) n,
	unnest(ARRAY['textfield', 'textarea', 'float', 'datepicker', 'datetime', 'select', 'multiselect', 'userpicker', 'multiuserpicker']) kind;
INSERT INTO field_contexts (id, field_id, all_projects) SELECT id, id, true FROM custom_fields;
INSERT INTO custom_options (field_id, context_id, value, position)
SELECT f.id, f.id, 'Choice ' || n, n FROM custom_fields f, generate_series(1, 50) n WHERE f.kind IN ('select', 'multiselect') ORDER BY f.id, n;
CREATE TEMP TABLE choices AS SELECT id, field_id, position FROM custom_options;
CREATE UNIQUE INDEX ON choices (field_id, position);
ANALYZE choices;
-- The first field of a kind has a value on half of the issues, the second on a quarter and the third on 2 %.
INSERT INTO custom_values (issue_id, field_id, position, short_text, document, amount, day, moment, option_id, account_id)
SELECT m.id, f.id, k, CASE WHEN f.kind = 'textfield' THEN s.text END,
	CASE WHEN f.kind = 'textarea' THEN jsonb_build_object('type', 'doc', 'version', 1, 'content', jsonb_build_array(
		jsonb_build_object('type', 'paragraph', 'content', jsonb_build_array(jsonb_build_object('type', 'text', 'text', s.text))))) END,
	CASE WHEN f.kind = 'float' THEN floor(v.r * 100) END, CASE WHEN f.kind = 'datepicker' THEN current_date - floor(v.r * 1000)::integer END,
	CASE WHEN f.kind = 'datetime' THEN now() - v.r * interval '3 years' END, c.id, CASE WHEN f.kind LIKE '%userpicker' THEN p.account_id END
FROM custom_fields f CROSS JOIN made m CROSS JOIN LATERAL generate_series(1, CASE WHEN f.kind LIKE 'multi%' THEN 2 ELSE 1 END) k
CROSS JOIN LATERAL (SELECT pg_temp.r(m.x * 1000 + f.id * 10 + k, 23) AS r) v
JOIN people p ON p.n = 1 + (floor(v.r * 200) + k * 200)
JOIN sentences s ON s.s = 1 + floor(v.r * 30000)
LEFT JOIN choices c ON c.field_id = f.id AND c.position = (k - 1) * 25 + 1 + floor(v.r * 25)
WHERE pg_temp.r(m.x * 1000 + f.id * 10, 24) < CASE right(f.name, 1) WHEN '1' THEN 0.5 WHEN '2' THEN 0.25 ELSE 0.02 END;
INSERT INTO permission_grants (scheme_id, permission, holder, field_id) SELECT 1, 'EDIT_ISSUES', 'userCustomField', id FROM custom_fields WHERE name = 'Userpicker 1';
UPDATE projects SET estimate_field_id = (SELECT id FROM custom_fields WHERE name = 'Float 1') WHERE key IN ('LARGE', 'PLAN');

-- What reports about the past read: up to four earlier statuses for each issue of the
-- two large projects, when it got its estimate, and how it came into its sprint.
CREATE TEMP TABLE lives AS SELECT m.*, i.status_id, i.sprint_id, i.created_at, now() - i.created_at AS age
FROM made m JOIN issues i ON i.id = m.id WHERE m.key IN ('LARGE', 'PLAN');
INSERT INTO issue_changes (issue_id, author_account_id, created_at, items)
SELECT l.id, p.account_id, l.created_at + l.age * k / (l.x % 5 + 1), jsonb_build_array(jsonb_build_object(
	'field', 'status', 'from', a.id::text, 'fromString', a.name, 'to', b.id::text, 'toString', b.name))
FROM lives l JOIN people p ON p.n = 1 CROSS JOIN LATERAL generate_series(1, l.x % 5) k
JOIN statuses a ON a.position = 1 + (l.x + k - 1) % 8
JOIN statuses b ON CASE WHEN k = l.x % 5 THEN b.id = l.status_id ELSE b.position = 1 + (l.x + k) % 8 END;
INSERT INTO issue_changes (issue_id, author_account_id, created_at, items)
SELECT l.id, p.account_id, l.created_at + l.age / 10, jsonb_build_array(jsonb_build_object(
	'field', f.name, 'fieldId', 'customfield_' || f.id, 'toString', v.amount::text))
FROM lives l JOIN people p ON p.n = 1 JOIN custom_fields f ON f.name = 'Float 1' JOIN custom_values v ON v.issue_id = l.id AND v.field_id = f.id;
INSERT INTO issue_changes (issue_id, author_account_id, created_at, items)
SELECT l.id, p.account_id, l.created_at + l.age / 2, jsonb_build_array(jsonb_build_object('field', 'sprint', 'to', s.id::text, 'toString', s.name))
FROM lives l JOIN people p ON p.n = 1 JOIN sprints s ON s.id = l.sprint_id;
