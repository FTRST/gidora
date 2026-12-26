// Package access checks project permissions for writes.
package access

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/httpapi"
)

const (
	Administrator = "Administrator"
	Member        = "Member"
	Viewer        = "Viewer"
)

// Require locks the project and returns its current lead. Read the role in
// a fresh snapshot after any concurrent membership change has finished.
func Require(ctx context.Context, tx pgx.Tx, viewer string, project int64, need string) (string, error) {
	var lead string
	missing := httpapi.Fail(http.StatusNotFound, "The project was not found.")
	err := tx.QueryRow(ctx, `SELECT p.lead_account_id FROM projects p JOIN users u ON u.account_id = $2
		WHERE p.id = $1 AND p.id IN (SELECT visible_projects($2)) AND u.active
		FOR UPDATE OF p FOR SHARE OF u`, project, viewer).Scan(&lead)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", missing
	}
	if err != nil {
		return "", err
	}
	var role *string
	if err := tx.QueryRow(ctx, "SELECT project_role($1, $2)", viewer, project).Scan(&role); err != nil {
		return "", err
	}
	if role == nil {
		return "", missing
	}
	if need == Viewer || *role == Administrator || need == Member && *role == Member {
		return lead, nil
	}
	return "", httpapi.Fail(http.StatusForbidden, "Your project role does not allow this change.")
}
