package notifications

import (
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

const usual = "all"

var (
	kinds   = []string{"assignment", "mention", "status", "comment"}
	choices = []string{usual, "app", "none"}
)

func (s service) settingsRoutes(mux *http.ServeMux) {
	const path = "/rest/gidora/1/notification-settings"
	mux.HandleFunc("GET "+path, s.Require(s.getSettings))
	mux.HandleFunc("PUT "+path, s.Require(s.setSettings))
}

func (s service) getSettings(w http.ResponseWriter, r *http.Request, u auth.User) error {
	out := map[string]string{}
	for _, kind := range kinds {
		out[kind] = usual
	}
	rows, err := s.DB.Query(r.Context(), "SELECT kind, choice FROM notification_settings WHERE account_id = $1", u.AccountID)
	if err != nil {
		return err
	}
	var kind, choice string
	if _, err := pgx.ForEachRow(rows, []any{&kind, &choice}, func() error {
		out[kind] = choice
		return nil
	}); err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

// setSettings leaves the kinds that aren't sent as they are.
func (s service) setSettings(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[map[string]string](w, r)
	if err != nil {
		return err
	}
	if in == nil {
		return httpapi.Fail(http.StatusBadRequest, "Send a JSON object.")
	}
	bad := map[string]string{}
	batch := &pgx.Batch{}
	// In a fixed order, so that two requests can't wait for each other.
	for _, kind := range kinds {
		choice, ok := in[kind]
		if !ok {
			continue
		}
		delete(in, kind)
		switch {
		case !slices.Contains(choices, choice):
			bad[kind] = "Send all, app or none."
		case choice == usual:
			batch.Queue("DELETE FROM notification_settings WHERE account_id = $1 AND kind = $2", u.AccountID, kind)
		default:
			batch.Queue(`INSERT INTO notification_settings (account_id, kind, choice) VALUES ($1, $2, $3)
				ON CONFLICT (account_id, kind) DO UPDATE SET choice = excluded.choice`, u.AccountID, kind, choice)
		}
	}
	for kind := range in {
		bad[kind] = "There is no such event."
	}
	if len(bad) > 0 {
		return httpapi.Invalid(bad)
	}
	if err := pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error { return tx.SendBatch(r.Context(), batch).Close() }); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
