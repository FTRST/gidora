package access

import "fmt"

// VisibleComment is the condition on a comment for VisibleIssue on its issue,
// and every statement that reads comments needs both. It takes only SQL from
// the caller. It is never NULL, so NOT works.
//
// The author always sees a limited comment, and so do server administrators,
// as with security levels. Project administrators have no exception.
func VisibleComment(comment, issue, viewer string) string {
	return fmt.Sprintf(`(%[1]s.visibility IS NULL OR %[1]s.author_account_id = %[3]s
		OR EXISTS (SELECT 1 FROM users admin WHERE admin.account_id = %[3]s AND admin.active AND admin.administrator)
		OR %[1]s.role_id IS NOT NULL AND (%[2]s.project_id, %[1]s.role_id) IN (SELECT r.project_id, r.role_id FROM project_roles r WHERE r.account_id = %[3]s)
		OR %[1]s.group_id IS NOT NULL AND %[1]s.group_id IN (SELECT g.group_id FROM group_people g WHERE g.account_id = %[3]s))`, comment, issue, viewer)
}
