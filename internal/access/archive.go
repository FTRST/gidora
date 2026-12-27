package access

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/httpapi"
)

// Listed is SQL for whether the issue belongs in lists such as searches: neither the
// issue nor its project is archived. It says nothing about who can see the issue,
// so use it with VisibleIssue. It takes only SQL from the caller.
func Listed(alias string) string {
	return "(" + InProject(alias) + " AND " + alias + ".project_id NOT IN (SELECT id FROM projects WHERE archived_at IS NOT NULL))"
}

// InProject is Listed for the pages of a single project, which show an archived
// project as it was.
func InProject(alias string) string { return alias + ".archived_at IS NULL" }

// RequireEvenArchived is RequireOnIssue for the few actions that an archived issue
// or project allows, such as bringing it back.
func RequireEvenArchived(ctx context.Context, tx pgx.Tx, viewer string, project, issue int64, need Permission) (Grants, error) {
	return require(ctx, tx, viewer, project, issue, need)
}

// refuseArchived is the one place that makes archived issues and projects
// read-only. The caller has locked both.
func refuseArchived(ctx context.Context, tx pgx.Tx, viewer string, project, issue int64) error {
	var archived bool
	if err := tx.QueryRow(ctx, `SELECT p.archived_at IS NOT NULL OR EXISTS (SELECT 1 FROM issues i WHERE i.id = $2 AND i.project_id = p.id AND i.archived_at IS NOT NULL AND `+VisibleIssue("i", "$3")+`)
		FROM projects p WHERE p.id = $1 AND p.id IN (SELECT visible_projects($3))`, project, issue, viewer).Scan(&archived); err != nil {
		return err
	}
	if archived {
		return httpapi.Archived
	}
	return nil
}

// Upkeep lets the rest of the transaction change archived issues too. It is for
// administrators who replace something that many issues use, such as a status.
func Upkeep(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, "SELECT set_config('gidora.upkeep', 'on', true)")
	return err
}

// OnlyBrowse is what is left of someone's permissions for something archived.
func OnlyBrowse(p Permission) bool { return p == BrowseProjects || p.Global() }
