package notifications

import (
	"fmt"

	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/fields"
)

// The events that a notification scheme can tell people about. The IDs are the
// published ones, and other packages only use this list.
const (
	issueCreated  int64 = 1
	issueUpdated  int64 = 2
	issueAssigned int64 = 3
	issueResolved int64 = 4
	commented     int64 = 6
	issueReopened int64 = 7
	workLogged    int64 = 10
	statusChanged int64 = 13
	commentEdited int64 = 14
)

// SchemeEvent is an event with its name for the API. The app has its own names.
type SchemeEvent struct {
	ID   int64
	Name string
}

// SchemeEvents lists the events in the order in which people should see them.
var SchemeEvents = []SchemeEvent{
	{issueCreated, "Issue created"},
	{issueUpdated, "Issue edited"},
	{issueAssigned, "Assignee changed"},
	{issueResolved, "Issue finished"},
	{issueReopened, "Issue reopened"},
	{statusChanged, "Status changed otherwise"},
	{commented, "Comment added"},
	{commentEdited, "Comment edited"},
	{workLogged, "Work logged"},
}

// MostThrough is how many people one change tells through all roles and groups
// of a scheme. If there are more who can see the issue, these lines tell nobody.
// The web app shows the number, and web/mock/notifications.ts repeats it.
const MostThrough = 100

// news is what a change means for people who aren't its new assignee and whom it
// doesn't mention. Each person hears about the one with the lowest rank that
// they didn't turn off.
type news struct {
	event int64
	rank  int
	kind  string
	what  string // for the kind update
}

func (e Event) news() []news {
	var all []news
	add := func(happened bool, n news) {
		if happened {
			all = append(all, n)
		}
	}
	status := statusChanged
	if e.Resolved {
		status = issueResolved
	} else if e.Reopened {
		status = issueReopened
	}
	add(e.Status, news{status, 4, "status", ""})
	add(e.CommentID != 0 && !e.Edited, news{commented, 5, "comment", ""})
	add(e.Created, news{issueCreated, 6, "update", "created"})
	add(e.Assignee != "" || e.Unassigned, news{issueAssigned, 7, "update", "assigned"})
	add(e.WorklogID != 0, news{workLogged, 8, "update", "workLogged"})
	add(e.CommentID != 0 && e.Edited, news{commentEdited, 9, "update", "commentEdited"})
	add(e.Updated, news{issueUpdated, 10, "update", "updated"})
	return all
}

// throughScheme is SQL for the people that the scheme of the project tells about
// the issue i. events, ranks, kinds and whats are parameters with the parts of
// news, and assignee is the one with the new assignee. Send still leaves out
// whoever can't see it.
func throughScheme(events, ranks, kinds, whats, assignee string) string {
	return fmt.Sprintf(`SELECT CASE WHEN mine THEN 1 ELSE rank END, CASE WHEN mine THEN 'assignment' ELSE kind END, account_id,
			CASE WHEN kind = 'comment' OR what = 'commentEdited' THEN 'comment' WHEN what = 'workLogged' THEN 'work' ELSE '' END,
			CASE WHEN NOT mine THEN what END
		FROM (
			SELECT n.rank, n.kind, n.what, told.account_id, l.event = %[8]d AND told.account_id = %[5]s AS mine
			FROM projects p JOIN notification_lines l ON l.scheme_id = p.notification_scheme_id
			JOIN unnest(%[1]s::bigint[], %[2]s::int[], %[3]s::text[], %[4]s::text[]) n(event, rank, kind, what) ON n.event = l.event
			CROSS JOIN LATERAL (
				SELECT i.assignee_account_id AS account_id WHERE l.kind = 'CurrentAssignee'
				UNION ALL SELECT i.reporter_account_id WHERE l.kind = 'Reporter'
				UNION ALL SELECT p.lead_account_id WHERE l.kind = 'ProjectLead'
				UNION ALL SELECT l.account_id WHERE l.kind = 'User'
				UNION ALL SELECT w.account_id FROM issue_watchers w WHERE l.kind = 'AllWatchers' AND w.issue_id = i.id AND w.watching
				UNION ALL SELECT v.account_id FROM custom_values v JOIN custom_fields f ON f.id = v.field_id AND NOT f.trashed
					WHERE v.field_id = l.field_id AND v.issue_id = i.id AND %[6]s
				UNION ALL SELECT m.account_id FROM (%[7]s) m WHERE (m.role_id = l.role_id OR m.group_id = l.group_id)
					AND (SELECT count(DISTINCT many.account_id) FROM notification_lines x JOIN (%[7]s) many ON many.role_id = x.role_id OR many.group_id = x.group_id
						JOIN users u ON u.account_id = many.account_id AND u.active
						WHERE x.scheme_id = p.notification_scheme_id AND x.event = ANY(%[1]s::bigint[]) AND %[9]s) <= %[10]d
			) told
			WHERE p.id = i.project_id AND told.account_id IS NOT NULL
		) scheme`, events, ranks, kinds, whats, assignee, fields.Exists("v.field_id", "i"),
		`SELECT r.account_id, r.role_id, NULL::uuid AS group_id FROM project_roles r WHERE r.project_id = i.project_id
			UNION ALL SELECT g.account_id, NULL, g.group_id FROM group_people g`,
		issueAssigned, access.SeesIssue("i", "u", ""), MostThrough)
}

// seesWork is SQL for whether an account can see the work entry that a
// notification n of the issue i is about, if there is one. It takes only SQL.
func seesWork(account string) string {
	return `(n.worklog_id IS NULL OR EXISTS (SELECT 1 FROM worklogs w WHERE w.id = n.worklog_id AND NOT w.deleted AND ` + access.VisibleComment("w", "i", account) + `))`
}
