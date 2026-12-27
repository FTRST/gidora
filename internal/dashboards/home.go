package dashboards

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

// home names the dashboard that u chose for their home page, if they can still see it.
func (s service) home(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var out api.HomePage
	err := s.DB.QueryRow(r.Context(), `SELECT d.id::text FROM home_dashboards h JOIN dashboards d ON d.id = h.dashboard_id
		WHERE h.account_id = $1 AND `+visible, u.AccountID).Scan(&out.DashboardId)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

// setHome chooses this dashboard, or takes back the choice if it is this one.
func (s service) setHome(w http.ResponseWriter, r *http.Request, u auth.User) error {
	query := "DELETE FROM home_dashboards WHERE dashboard_id = $1 AND account_id = $2"
	if r.Method == "PUT" {
		query = `INSERT INTO home_dashboards(dashboard_id, account_id) VALUES($1, $2)
			ON CONFLICT (account_id) DO UPDATE SET dashboard_id = excluded.dashboard_id`
	}
	err := s.with(r, u, false, func(tx pgx.Tx, id int64) error {
		_, err := tx.Exec(r.Context(), query, id, u.AccountID)
		return err
	})
	if err == nil {
		w.WriteHeader(http.StatusNoContent)
	}
	return err
}
