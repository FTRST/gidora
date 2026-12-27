// Package trash brings deleted projects back. Package projects lists them and
// deletes them for good.
package trash

import (
	"context"
	"net/http"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/events"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/projects"
	"github.com/occupysaas/gidora/internal/workflows"
)

type service struct {
	auth     *auth.Service
	projects *projects.Service
}

// Routes adds the operations that restore a project.
func Routes(mux *http.ServeMux, a *auth.Service, p *projects.Service) {
	s := service{a, p}
	mux.HandleFunc("POST /rest/api/3/project/{projectIdOrKey}/restore", a.Require(s.published))
	mux.HandleFunc("POST /rest/gidora/1/project/{projectIdOrKey}/restore", a.Require(s.own))
}

var adminsOnly = httpapi.Fail(http.StatusForbidden, "Only server administrators can restore projects.")

// published is Jira's operation, which also brings archived projects back. It can't
// take another key.
func (s service) published(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if _, found, err := s.projects.Unarchive(r.Context(), u, r.PathValue("projectIdOrKey")); err != nil {
		return err
	} else if found {
		return s.projects.Get(w, r, u)
	}
	out, err := s.restore(r.Context(), u, r.PathValue("projectIdOrKey"), nil)
	if err != nil {
		return err
	}
	r.SetPathValue("projectIdOrKey", out.Id)
	return s.projects.Get(w, r, u)
}

// own takes another key and answers with what restoring changed.
func (s service) own(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[api.ProjectRestoration](w, r)
	if err != nil {
		return err
	}
	if in.Key != nil && !projects.ValidKey(*in.Key) {
		return httpapi.Invalid(map[string]string{"projectKey": "Use 2 to 10 capital letters or digits, starting with a letter."})
	}
	out, err := s.restore(r.Context(), u, r.PathValue("projectIdOrKey"), in.Key)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

func (s service) restore(ctx context.Context, u auth.User, idOrKey string, newKey *string) (out api.RestoredProject, err error) {
	if !access.Administer.Allows(u.Administrator, nil) {
		return out, adminsOnly
	}
	err = pgx.BeginFunc(ctx, s.auth.DB, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, u.AccountID, "api"); err != nil {
			return err
		}
		// The order of an import. Both of these come before projects and keys.
		if err := workflows.LockChanges(ctx, tx); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared(hashtext('role deletion'))"); err != nil {
			return err
		}
		var admin bool
		if err := tx.QueryRow(ctx, "SELECT active AND administrator FROM users WHERE account_id = $1 FOR SHARE", u.AccountID).Scan(&admin); err != nil {
			return err
		}
		if !admin {
			return adminsOnly
		}
		p, err := lock(ctx, tx, idOrKey)
		if err != nil {
			return err
		}
		// Whoever takes types out of a scheme looks for issues here and in the trash.
		if err := metadata.LockTypes(ctx, tx, false); err != nil {
			return err
		}
		if p.Unfinished {
			return &httpapi.Error{Status: http.StatusConflict, Fields: map[string]string{
				"import": "The import of this project from Jira had not finished. Delete it for good and import it again.",
			}}
		}
		key := p.Key
		if newKey != nil {
			key = *newKey
		}
		if err := projects.TakeKey(ctx, tx, u.AccountID, p.ID, key); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE projects SET key = $2, deleted_at = NULL, deleted_by = NULL, trashed_keys = '{}'
			WHERE id = $1`, p.ID, key); err != nil {
			return err
		}
		out = api.RestoredProject{Id: strconv.FormatInt(p.ID, 10), Key: key}
		if out.LostKeys, err = formerKeys(ctx, tx, p, key); err != nil {
			return err
		}
		if out.Statuses, out.LeftBacklog, err = workflows.Repair(ctx, tx, u, p.ID); err != nil {
			return err
		}
		return events.Queue(ctx, tx, events.Event{Kind: events.ProjectRestored, Actor: u.AccountID, Project: p.ID})
	})
	return out, err
}

type project struct {
	ID         int64
	Key        string
	FormerKeys []string
	Unfinished bool
}

// lock finds a project in the trash and keeps it and its schemes as they are.
func lock(ctx context.Context, tx pgx.Tx, idOrKey string) (project, error) {
	rows, err := tx.Query(ctx, `SELECT id, key, trashed_keys, import_unfinished FROM projects
		WHERE deleted_at IS NOT NULL AND (id::text = $1 OR key = $1) ORDER BY id FOR UPDATE`, idOrKey)
	if err != nil {
		return project{}, err
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[project])
	switch {
	case err != nil:
		return project{}, err
	case len(found) == 0:
		return project{}, httpapi.Fail(http.StatusNotFound, "The project was not found.")
	case len(found) > 1:
		return project{}, httpapi.Fail(http.StatusConflict, "Several projects in the trash had this key. Use the ID.")
	}
	// Whoever deletes a scheme locks it, and then looks for projects with it.
	for _, scheme := range []string{"permission", "security", "notification"} {
		if _, err := tx.Exec(ctx, `SELECT FROM `+scheme+`_schemes s JOIN projects p ON p.`+scheme+`_scheme_id = s.id
			WHERE p.id = $1 FOR SHARE OF s`, found[0].ID); err != nil {
			return project{}, err
		}
	}
	return found[0], nil
}

// formerKeys gives the project back the keys that it had, so that old links work,
// and returns the ones that other projects have by now. TakeKey holds the lock.
func formerKeys(ctx context.Context, tx pgx.Tx, p project, key string) ([]string, error) {
	had := slices.DeleteFunc(append(p.FormerKeys, p.Key), func(k string) bool { return k == key })
	rows, err := tx.Query(ctx, `WITH had AS (SELECT unnest($2::text[]) AS key),
		back AS (INSERT INTO former_project_keys (key, project_id)
			SELECT key, $1::bigint FROM had WHERE project_with_key(key) IS NULL RETURNING key)
		SELECT key FROM had WHERE key NOT IN (SELECT key FROM back) ORDER BY key`, p.ID, had)
	if err != nil {
		return nil, err
	}
	lost, err := pgx.CollectRows(rows, pgx.RowTo[string])
	return append([]string{}, lost...), err
}
