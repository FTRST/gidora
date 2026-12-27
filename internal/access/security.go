package access

import "fmt"

// VisibleIssue takes only SQL from the caller, never request text. With a
// parameter for viewer the three membership sets are independent of the row.
func VisibleIssue(alias, viewer string) string {
	return fmt.Sprintf(`(%[1]s.project_id IN (SELECT visible_projects(%[2]s)) AND (
		%[1]s.level_id IS NULL OR EXISTS (SELECT 1 FROM users admin WHERE admin.account_id = %[2]s AND admin.active AND admin.administrator)
		OR (%[1]s.project_id, %[1]s.level_id) IN (SELECT * FROM open_levels(%[2]s))
		OR %[1]s.reporter_account_id = %[2]s AND %[1]s.level_id IN (SELECT level_id FROM security_members WHERE holder = 'reporter')
		OR %[1]s.assignee_account_id IS NOT NULL AND %[1]s.assignee_account_id = %[2]s AND %[1]s.level_id IN (SELECT level_id FROM security_members WHERE holder = 'assignee')))`, alias, viewer)
}

// VisibleLevel includes levels that the viewer knows only through a specific issue.
// The caller joins projects p and security_levels l.
func VisibleLevel(viewer string) string {
	return `(p.id IN (SELECT visible_projects(` + viewer + `)) AND (
		EXISTS (SELECT 1 FROM users admin WHERE admin.account_id = ` + viewer + ` AND admin.active AND admin.administrator)
		OR (p.id,l.id) IN (SELECT * FROM open_levels(` + viewer + `))
		OR (p.id,l.id) IN (SELECT i.project_id,i.level_id FROM issues i WHERE i.level_id IS NOT NULL AND ` + VisibleIssue("i", viewer) + `)))`
}

// SeesIssue is VisibleIssue for a user u of a join with many people and issues.
// It asks who can see each project and level once, for all rows. People can limit
// that to some account IDs with the end of a condition, such as "= ANY($1)".
func SeesIssue(alias, u, people string) string {
	in := func(column string) string {
		if people == "" {
			return ""
		}
		return " AND " + column + " " + people
	}
	return fmt.Sprintf(`(%[1]s.project_id IN (SELECT id FROM projects WHERE deleted_at IS NULL)
		AND (%[2]s.active AND %[2]s.administrator OR (%[1]s.project_id, %[2]s.account_id) IN (
			SELECT g.project_id, g.account_id FROM project_permissions g WHERE g.permission = 'BROWSE_PROJECTS'%[3]s))
		AND (%[1]s.level_id IS NULL OR %[2]s.active AND %[2]s.administrator
			OR (%[1]s.project_id, %[1]s.level_id, %[2]s.account_id) IN (SELECT v.project_id, v.level_id, v.account_id FROM level_people v WHERE true%[4]s)
			OR %[1]s.reporter_account_id = %[2]s.account_id AND %[1]s.level_id IN (SELECT level_id FROM security_members WHERE holder = 'reporter')
			OR %[1]s.assignee_account_id IS NOT NULL AND %[1]s.assignee_account_id = %[2]s.account_id AND %[1]s.level_id IN (SELECT level_id FROM security_members WHERE holder = 'assignee')))`,
		alias, u, in("g.account_id"), in("v.account_id"))
}

// VoterIDs counts every active voter with access. For a search by person,
// also hide accounts outside the viewer's directory.
func VoterIDs(byPerson bool) string {
	known := ""
	if byPerson {
		known = " AND v.account_id IN (SELECT visible_users($1))"
	}
	return `ARRAY(SELECT v.account_id FROM issue_votes v JOIN users u USING (account_id)
		WHERE v.issue_id = i.id AND u.active AND ` + VisibleIssue("i", "v.account_id") + known + " ORDER BY v.account_id)"
}
