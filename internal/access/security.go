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
