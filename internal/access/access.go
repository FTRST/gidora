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

// LeadRole is the one role whose grants cannot change.
const LeadRole int64 = 1

type Permission string

const (
	BrowseProjects       Permission = "BROWSE_PROJECTS"
	CreateIssues         Permission = "CREATE_ISSUES"
	EditIssues           Permission = "EDIT_ISSUES"
	TransitionIssues     Permission = "TRANSITION_ISSUES"
	ScheduleIssues       Permission = "SCHEDULE_ISSUES"
	ManageSprints        Permission = "MANAGE_SPRINTS_PERMISSION"
	AssignIssues         Permission = "ASSIGN_ISSUES"
	AssignableUser       Permission = "ASSIGNABLE_USER"
	ModifyReporter       Permission = "MODIFY_REPORTER"
	DeleteIssues         Permission = "DELETE_ISSUES"
	AddComments          Permission = "ADD_COMMENTS"
	EditOwnComments      Permission = "EDIT_OWN_COMMENTS"
	DeleteAllComments    Permission = "DELETE_ALL_COMMENTS"
	DeleteOwnComments    Permission = "DELETE_OWN_COMMENTS"
	CreateAttachments    Permission = "CREATE_ATTACHMENTS"
	DeleteAllAttachments Permission = "DELETE_ALL_ATTACHMENTS"
	DeleteOwnAttachments Permission = "DELETE_OWN_ATTACHMENTS"
	ManageWatchers       Permission = "MANAGE_WATCHERS"
	AdministerProjects   Permission = "ADMINISTER_PROJECTS"
	Administer           Permission = "ADMINISTER"
	CreateProject        Permission = "CREATE_PROJECT"
	UserPicker           Permission = "USER_PICKER"
)

type rule struct {
	name        string
	serverAdmin bool
	global      bool
	everyone    bool
}

var rules = map[Permission]rule{
	BrowseProjects:       {name: "Browse projects", serverAdmin: true},
	CreateIssues:         {name: "Create issues", serverAdmin: true},
	EditIssues:           {name: "Edit issues", serverAdmin: true},
	TransitionIssues:     {name: "Change issue status", serverAdmin: true},
	ScheduleIssues:       {name: "Order issues and move them to or from the backlog", serverAdmin: true},
	ManageSprints:        {name: "Manage sprints", serverAdmin: true},
	AssignIssues:         {name: "Assign issues", serverAdmin: true},
	AssignableUser:       {name: "Be assigned issues"},
	ModifyReporter:       {name: "Change the reporter", serverAdmin: true},
	DeleteIssues:         {name: "Delete issues", serverAdmin: true},
	AddComments:          {name: "Add comments", serverAdmin: true},
	EditOwnComments:      {name: "Edit own comments", serverAdmin: true},
	DeleteAllComments:    {name: "Delete any comment", serverAdmin: true},
	DeleteOwnComments:    {name: "Delete own comments", serverAdmin: true},
	CreateAttachments:    {name: "Add files", serverAdmin: true},
	DeleteAllAttachments: {name: "Delete any file", serverAdmin: true},
	DeleteOwnAttachments: {name: "Delete own files", serverAdmin: true},
	ManageWatchers:       {name: "Manage other people’s watches", serverAdmin: true},
	AdministerProjects:   {name: "Manage projects", serverAdmin: true},
	Administer:           {name: "Manage the server", serverAdmin: true, global: true},
	CreateProject:        {name: "Create projects", serverAdmin: true, global: true},
	UserPicker:           {name: "Search visible people", global: true, everyone: true},
}

func All() []Permission {
	keys := make([]Permission, 0, len(rules))
	for key := range rules {
		keys = append(keys, key)
	}
	return keys
}

func (p Permission) Name() string     { return rules[p].name }
func (p Permission) Global() bool     { return rules[p].global }
func (p Permission) Assignable() bool { return p.Name() != "" && !p.Global() && p != ModifyReporter }

func (p Permission) Allows(serverAdmin bool, keys []string) bool {
	r := rules[p]
	return r.everyone || serverAdmin && r.serverAdmin || p.Assignable() && slices.Contains(keys, string(p))
}

var Forbidden = httpapi.Fail(http.StatusForbidden, "Your project role does not allow this change.")

type Grants struct {
	Lead  string
	admin bool
	keys  []string
}

func (g Grants) Can(p Permission) bool { return p.Allows(g.admin, g.keys) }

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
	if err := LockRoles(ctx, tx, viewer, project, viewer); err != nil {
		return Grants{}, err
	}
	err = tx.QueryRow(ctx, `SELECT ARRAY(
			SELECT permission FROM project_roles m JOIN role_permissions USING (role_id)
			WHERE m.project_id = p.id AND m.account_id = $1)
		FROM visible_projects($1) AS p(id) WHERE p.id = $2`, viewer, project).Scan(&g.keys)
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

// LockRoles also locks the groups that give the roles. It runs after the project lock. Read permissions in a fresh snapshot
// afterwards, in case a grant changed while we waited.
func LockRoles(ctx context.Context, tx pgx.Tx, viewer string, project int64, account string) error {
	// Someone who leaves a group must not finish a change with its role.
	if _, err := tx.Exec(ctx, `SELECT g.id FROM groups g JOIN project_groups p ON p.group_id = g.id
		WHERE p.project_id = $1 AND g.id IN (SELECT group_id FROM group_people WHERE account_id = $2)
			AND p.project_id IN (SELECT visible_projects($3))
		ORDER BY g.id FOR SHARE OF g`, project, account, viewer); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `SELECT r.id FROM roles r JOIN project_roles m ON m.role_id = r.id
		WHERE m.project_id = $1 AND m.account_id = $2 AND m.project_id IN (SELECT visible_projects($3))
		ORDER BY r.id FOR SHARE OF r`, project, account, viewer)
	return err
}
