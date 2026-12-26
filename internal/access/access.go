// Package access lists and checks the built-in permissions.
package access

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/httpapi"
)

const (
	Administrator = "Administrator"
	Member        = "Member"
	Viewer        = "Viewer"
)

type Permission string

const (
	BrowseProjects     Permission = "BROWSE_PROJECTS"
	CreateIssues       Permission = "CREATE_ISSUES"
	EditIssues         Permission = "EDIT_ISSUES"
	TransitionIssues   Permission = "TRANSITION_ISSUES"
	ScheduleIssues     Permission = "SCHEDULE_ISSUES"
	AssignIssues       Permission = "ASSIGN_ISSUES"
	AssignableUser     Permission = "ASSIGNABLE_USER"
	ModifyReporter     Permission = "MODIFY_REPORTER"
	DeleteIssues       Permission = "DELETE_ISSUES"
	AddComments        Permission = "ADD_COMMENTS"
	EditOwnComments    Permission = "EDIT_OWN_COMMENTS"
	DeleteAllComments  Permission = "DELETE_ALL_COMMENTS"
	DeleteOwnComments  Permission = "DELETE_OWN_COMMENTS"
	ManageWatchers     Permission = "MANAGE_WATCHERS"
	AdministerProjects Permission = "ADMINISTER_PROJECTS"
	Administer         Permission = "ADMINISTER"
	CreateProject      Permission = "CREATE_PROJECT"
	UserPicker         Permission = "USER_PICKER"
)

type rule struct {
	name        string
	roles       []string
	serverAdmin bool
	global      bool
	everyone    bool
}

var (
	members = []string{Administrator, Member}
	admins  = []string{Administrator}
	rules   = map[Permission]rule{
		BrowseProjects:     {name: "Browse projects", roles: []string{Administrator, Member, Viewer}, serverAdmin: true},
		CreateIssues:       {name: "Create issues", roles: members, serverAdmin: true},
		EditIssues:         {name: "Edit issues", roles: members, serverAdmin: true},
		TransitionIssues:   {name: "Change issue status", roles: members, serverAdmin: true},
		ScheduleIssues:     {name: "Order issues and move them to or from the backlog", roles: members, serverAdmin: true},
		AssignIssues:       {name: "Assign issues", roles: members, serverAdmin: true},
		AssignableUser:     {name: "Be assigned issues", roles: members},
		ModifyReporter:     {name: "Change the reporter", serverAdmin: true},
		DeleteIssues:       {name: "Delete issues", roles: members, serverAdmin: true},
		AddComments:        {name: "Add comments", roles: members, serverAdmin: true},
		EditOwnComments:    {name: "Edit own comments", roles: members, serverAdmin: true},
		DeleteAllComments:  {name: "Delete any comment", roles: admins, serverAdmin: true},
		DeleteOwnComments:  {name: "Delete own comments", roles: members, serverAdmin: true},
		ManageWatchers:     {name: "Manage other people’s watches", roles: admins, serverAdmin: true},
		AdministerProjects: {name: "Manage projects", roles: admins, serverAdmin: true},
		Administer:         {name: "Manage the server", serverAdmin: true, global: true},
		CreateProject:      {name: "Create projects", serverAdmin: true, global: true},
		UserPicker:         {name: "Search visible people", global: true, everyone: true},
	}
)

func All() []Permission {
	keys := make([]Permission, 0, len(rules))
	for key := range rules {
		keys = append(keys, key)
	}
	return keys
}

func (p Permission) Name() string    { return rules[p].name }
func (p Permission) Global() bool    { return rules[p].global }
func (p Permission) Roles() []string { return rules[p].roles }

// Allows takes the actual membership, since server administrators can
// work without one but cannot be assigned issues that way.
func (p Permission) Allows(serverAdmin bool, role string) bool {
	r := rules[p]
	return r.everyone || serverAdmin && r.serverAdmin || slices.Contains(r.roles, role)
}

var Forbidden = httpapi.Fail(http.StatusForbidden, "Your project role does not allow this change.")

type Grants struct {
	Lead  string
	admin bool
	role  string
}

func (g Grants) Can(p Permission) bool { return p.Allows(g.admin, g.role) }

// Require locks the project and returns the current grants and lead. Read the role in
// a fresh snapshot after any concurrent membership change has finished.
func Require(ctx context.Context, tx pgx.Tx, viewer string, project int64, need Permission) (Grants, error) {
	var g Grants
	missing := httpapi.Fail(http.StatusNotFound, "The project was not found.")
	err := tx.QueryRow(ctx, `SELECT p.lead_account_id, u.administrator FROM projects p JOIN users u ON u.account_id = $2
		WHERE p.id = $1 AND p.id IN (SELECT visible_projects($2)) AND u.active
		FOR UPDATE OF p FOR SHARE OF u`, project, viewer).Scan(&g.Lead, &g.admin)
	if errors.Is(err, pgx.ErrNoRows) {
		return Grants{}, missing
	}
	if err != nil {
		return Grants{}, err
	}
	err = tx.QueryRow(ctx, `SELECT coalesce(m.role, '') FROM visible_projects($1) AS p(id)
		LEFT JOIN project_members m ON m.project_id = p.id AND m.account_id = $1 WHERE p.id = $2`, viewer, project).Scan(&g.role)
	if errors.Is(err, pgx.ErrNoRows) {
		return Grants{}, missing
	}
	if err != nil {
		return Grants{}, err
	}
	if g.Can(need) {
		return g, nil
	}
	return Grants{}, Forbidden
}
