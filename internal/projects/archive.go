package projects

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/events"
	"github.com/occupysaas/gidora/internal/httpapi"
)

func (s *Service) archive(w http.ResponseWriter, r *http.Request, u auth.User) error {
	p, err := s.find(r, u)
	if err != nil {
		return err
	}
	err = pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		return setArchived(r.Context(), tx, u, p.ID, true)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// Unarchive brings an archived project back. It returns false if u can't see such
// a project, which may still be in the trash.
func (s *Service) Unarchive(ctx context.Context, u auth.User, idOrKey string) (Project, bool, error) {
	p, err := s.Find(ctx, u, idOrKey)
	if err == notFound || err == nil && p.Archived == nil {
		return Project{}, false, nil
	}
	if err != nil {
		return Project{}, false, err
	}
	return p, true, pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		return setArchived(ctx, tx, u, p.ID, false)
	})
}

// setArchived changes nothing about the issues. Triggers drop the work of rules
// that waits.
func setArchived(ctx context.Context, tx pgx.Tx, u auth.User, project int64, away bool) error {
	if err := audit.Record(ctx, tx, u.AccountID, "api"); err != nil {
		return err
	}
	if _, err := access.RequireEvenArchived(ctx, tx, u.AccountID, project, 0, access.AdministerProjects); err != nil {
		return err
	}
	var importing bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM jira_imports WHERE project_id = $1 AND state = 'running' AND project_id IN (SELECT visible_projects($2)))",
		project, u.AccountID).Scan(&importing); err != nil {
		return err
	}
	if away && importing {
		return httpapi.Fail(http.StatusConflict, "The import of this project from Jira has not finished.")
	}
	sql, kind := "archived_at = NULL, archived_by = NULL", events.ProjectUnarchived
	if away {
		sql, kind = "archived_at = statement_timestamp(), archived_by = $2", events.ProjectArchived
	}
	tag, err := tx.Exec(ctx, "UPDATE projects SET "+sql+" WHERE id = $1 AND (archived_at IS NULL) = $3 AND id IN (SELECT visible_projects($2))", project, u.AccountID, away)
	if err != nil || tag.RowsAffected() == 0 { // someone was faster
		return err
	}
	return events.Queue(ctx, tx, events.Event{Kind: kind, Actor: u.AccountID, Project: project})
}
