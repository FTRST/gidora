package notifications

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

const (
	usual = "all"
	// For a project, the general choice.
	general = "general"
)

var (
	kinds   = []string{"assignment", "mention", "status", "comment", "update", "message", "rule"}
	choices = []string{usual, "app", "none"}
)

func (s service) settingsRoutes(mux *http.ServeMux) {
	const path = "/rest/gidora/1/notification-settings"
	mux.HandleFunc("GET "+path, s.Require(s.getSettings))
	mux.HandleFunc("PUT "+path, s.Require(s.setSettings))
	mux.HandleFunc("GET "+path+"/project", s.Require(s.getProjectSettings))
	mux.HandleFunc("PUT "+path+"/project/{projectIdOrKey}", s.Require(s.setProjectSettings))
}

// choice is SQL for what an account chose for a kind of event in a project. It
// takes only SQL.
func choice(account, project, kind string) string {
	return `coalesce(
		(SELECT s.choice FROM notification_project_settings s WHERE s.account_id = ` + account + ` AND s.project_id = ` + project + ` AND s.kind = ` + kind + `),
		(SELECT s.choice FROM notification_settings s WHERE s.account_id = ` + account + ` AND s.kind = ` + kind + `), 'all')`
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

// readChoices returns the kinds that were sent, with their choices.
func readChoices(w http.ResponseWriter, r *http.Request, allowed []string) (map[string]string, error) {
	in, err := httpapi.Read[map[string]string](w, r)
	if err != nil {
		return nil, err
	}
	if in == nil {
		return nil, httpapi.Fail(http.StatusBadRequest, "Send a JSON object.")
	}
	bad := map[string]string{}
	for kind, choice := range in {
		if !slices.Contains(kinds, kind) {
			bad[kind] = "There is no such event."
		} else if !slices.Contains(allowed, choice) {
			bad[kind] = "Send " + strings.Join(allowed[:len(allowed)-1], ", ") + " or " + allowed[len(allowed)-1] + "."
		}
	}
	if len(bad) > 0 {
		return nil, httpapi.Invalid(bad)
	}
	return in, nil
}

// setSettings leaves the kinds that aren't sent as they are.
func (s service) setSettings(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := readChoices(w, r, choices)
	if err != nil {
		return err
	}
	batch := &pgx.Batch{}
	// In a fixed order, so that two requests can't wait for each other.
	for _, kind := range kinds {
		switch choice, ok := in[kind]; {
		case !ok:
		case choice == usual:
			batch.Queue("DELETE FROM notification_settings WHERE account_id = $1 AND kind = $2", u.AccountID, kind)
		default:
			batch.Queue(`INSERT INTO notification_settings (account_id, kind, choice) VALUES ($1, $2, $3)
				ON CONFLICT (account_id, kind) DO UPDATE SET choice = excluded.choice`, u.AccountID, kind, choice)
		}
	}
	if err := pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error { return tx.SendBatch(r.Context(), batch).Close() }); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// getProjectSettings returns the projects with choices of their own. Those that
// the person can't see now keep theirs, but aren't mentioned.
func (s service) getProjectSettings(w http.ResponseWriter, r *http.Request, u auth.User) error {
	rows, err := s.DB.Query(r.Context(), `SELECT p.id::text, p.key, p.name, jsonb_object_agg(s.kind, s.choice)
		FROM notification_project_settings s JOIN projects p ON p.id = s.project_id
		WHERE s.account_id = $1 AND p.id IN (SELECT visible_projects($1))
		GROUP BY p.id ORDER BY lower(p.name), p.id`, u.AccountID)
	if err != nil {
		return err
	}
	type project struct {
		ID      string            `json:"id"`
		Key     string            `json:"key"`
		Name    string            `json:"name"`
		Choices map[string]string `json:"choices"`
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[project])
	if err != nil {
		return err
	}
	for _, p := range out {
		for _, kind := range kinds {
			if p.Choices[kind] == "" {
				p.Choices[kind] = general
			}
		}
	}
	httpapi.JSON(w, http.StatusOK, append([]project{}, out...))
	return nil
}

// setProjectSettings also leaves the kinds that aren't sent as they are.
func (s service) setProjectSettings(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var project int64
	err := s.DB.QueryRow(r.Context(), `SELECT p.id FROM projects p WHERE p.id IN (SELECT visible_projects($1))
		AND (p.id::text = $2 OR p.id = project_with_key($2))`, u.AccountID, r.PathValue("projectIdOrKey")).Scan(&project)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpapi.Fail(http.StatusNotFound, "The project was not found.")
	}
	if err != nil {
		return err
	}
	in, err := readChoices(w, r, append([]string{general}, choices...))
	if err != nil {
		return err
	}
	batch := &pgx.Batch{}
	for _, kind := range kinds {
		switch choice, ok := in[kind]; {
		case !ok:
		case choice == general:
			batch.Queue("DELETE FROM notification_project_settings WHERE account_id = $1 AND project_id = $2 AND kind = $3", u.AccountID, project, kind)
		default:
			// The project may be deleted by now.
			batch.Queue(`INSERT INTO notification_project_settings (account_id, project_id, kind, choice)
				SELECT $1, p.id, $3, $4 FROM projects p WHERE p.id = $2 AND p.id IN (SELECT visible_projects($1)) FOR KEY SHARE
				ON CONFLICT (account_id, project_id, kind) DO UPDATE SET choice = excluded.choice`, u.AccountID, project, kind, choice)
		}
	}
	if err := pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error { return tx.SendBatch(r.Context(), batch).Close() }); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
