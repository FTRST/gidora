package attachments

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

var (
	adminsOnly     = httpapi.Fail(http.StatusForbidden, "Only server administrators can see and change the limits for files.")
	managersOnly   = httpapi.Fail(http.StatusForbidden, "Only people who can manage the project can see what its files use.")
	missingProject = httpapi.Fail(http.StatusNotFound, "The project was not found.")
	wrongLimit     = httpapi.Invalid(map[string]string{"limit": "Send the limit as a whole number of bytes that isn't negative, or null for none."})
	// These name no sizes: only people who manage the project may know what its
	// files use.
	errFull  = noRoom("none", "This project has no room for more files. Delete some, or ask a server administrator for more room.")
	errNoFit = noRoom("some", "These files don't fit in the room that this project has left. Send fewer or smaller files, or ask a server administrator for more room.")
)

// noRoom refuses files that a project can't take. left goes into errors as
// room: none, or some that is less than the files need. The web app reads it
// to tell the two apart, and both from a file that is too large.
func noRoom(left, message string) *httpapi.Error {
	return &httpapi.Error{Status: http.StatusRequestEntityTooLarge, Message: message, Fields: map[string]string{"room": left}}
}

// reader is a pool, a connection or a transaction.
type reader interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

// use is a project, its own limit in bytes and what its files use.
type use struct {
	ID        int64
	Key, Name string
	Deleted   bool
	Limit     *int64
	Used      int64
}

// uses reads the projects that viewer can see and, for a server administrator,
// those in the trash. rest continues the WHERE clause, and its own arguments
// start at $2.
//
// It adds up every complete file of a project, also on issues that viewer
// can't see. They fill the server just the same, and the sum names none of
// them. Previews and unfinished uploads don't count. Nothing stores the sum: it
// would have to follow every deleted issue and project.
func uses(ctx context.Context, db reader, viewer, rest string, args ...any) ([]use, error) {
	const all = `SELECT p.id, p.key, p.name, p.deleted_at IS NOT NULL, p.file_limit,
			coalesce(used.size, 0)::bigint
		FROM projects p LEFT JOIN (SELECT i.project_id, sum(a.size) AS size FROM attachments a JOIN issues i ON i.id = a.issue_id
			WHERE a.created_at IS NOT NULL GROUP BY i.project_id) used ON used.project_id = p.id
		WHERE (p.id IN (SELECT visible_projects($1)) OR p.deleted_at IS NOT NULL
			AND EXISTS (SELECT 1 FROM users WHERE account_id = $1 AND active AND administrator))`
	rows, err := db.Query(ctx, all+" "+rest, append([]any{viewer}, args...)...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[use])
}

// limits returns the limit of a project that viewer can see, and the default
// for projects without their own. Both are in bytes, and nil if there is none.
func limits(ctx context.Context, db reader, viewer string, project int64) (own, fallback *int64, err error) {
	err = db.QueryRow(ctx, `SELECT p.file_limit, s.project_limit FROM projects p CROSS JOIN file_settings s
		WHERE p.id = $1 AND p.id IN (SELECT visible_projects($2))`, project, viewer).Scan(&own, &fallback)
	if errors.Is(err, pgx.ErrNoRows) {
		err = missingProject
	}
	return own, fallback, err
}

// Room says how many more bytes the complete files of a project may use. It is
// nil if nothing limits them, and 0 if they are at the limit or over it. Without
// a limit it adds nothing up.
//
// Two requests that ask at the same moment get the same answer. So whoever
// shows new files asks again in the transaction that shows them, after
// access.Require or issues.FindToChange has locked the project.
func Room(ctx context.Context, db reader, viewer string, project int64) (*int64, error) {
	limit, fallback, err := limits(ctx, db, viewer, project)
	if limit == nil {
		limit = fallback
	}
	if err != nil || limit == nil {
		return nil, err
	}
	found, err := uses(ctx, db, viewer, "AND p.id = $2", project)
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, missingProject
	}
	return new(max(*limit-found[0].Used, 0)), nil
}

// readLimit reads a body such as {"limit": 1048576}. With null there is none.
func readLimit(w http.ResponseWriter, r *http.Request) (*int64, error) {
	body, err := httpapi.Read[map[string]json.RawMessage](w, r)
	if err != nil {
		return nil, err
	}
	var limit *int64
	if raw, sent := body["limit"]; !sent || json.Unmarshal(raw, &limit) != nil || limit != nil && *limit < 0 {
		return nil, wrongLimit
	}
	return limit, nil
}

// fileLimits lists what the files of every project use, also in the trash.
func (s *Service) fileLimits(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return adminsOnly
	}
	out := api.FileLimits{Projects: []api.ProjectFileUse{}}
	if err := s.DB.QueryRow(r.Context(), "SELECT project_limit FROM file_settings").Scan(&out.DefaultLimit); err != nil {
		return err
	}
	found, err := uses(r.Context(), s.DB, u.AccountID, "ORDER BY p.key, p.id")
	if err != nil {
		return err
	}
	for _, p := range found {
		out.Projects = append(out.Projects, api.ProjectFileUse{
			Id: strconv.FormatInt(p.ID, 10), Key: p.Key, Name: p.Name, Deleted: p.Deleted, Used: p.Used, Limit: p.Limit,
		})
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

// setDefaultLimit changes the limit for projects without their own. A lower
// limit deletes nothing. It only stops new files.
func (s *Service) setDefaultLimit(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return adminsOnly
	}
	limit, err := readLimit(w, r)
	if err != nil {
		return err
	}
	// The person may have stopped being an administrator since the request began.
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, u.AccountID, "api"); err != nil {
			return err
		}
		done, err := tx.Exec(ctx, `UPDATE file_settings SET project_limit = $2
			WHERE EXISTS (SELECT 1 FROM users WHERE account_id = $1 AND active AND administrator)`, u.AccountID, limit)
		if err != nil {
			return err
		}
		if done.RowsAffected() == 0 {
			return adminsOnly
		}
		return nil
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// project returns the ID of the project that r names, if u can see it, and
// whether u may manage it.
func (s *Service) project(r *http.Request, u auth.User) (id int64, manages bool, err error) {
	err = s.DB.QueryRow(r.Context(), `SELECT p.id, v.administrator OR EXISTS (SELECT 1 FROM project_permissions g
			WHERE g.project_id = p.id AND g.account_id = v.account_id AND g.permission = $3)
		FROM projects p JOIN users v ON v.account_id = $2 AND v.active
		WHERE (p.id::text = $1 OR p.id = project_with_key($1)) AND p.id IN (SELECT visible_projects($2))`,
		strings.ToUpper(r.PathValue("projectIdOrKey")), u.AccountID, access.AdministerProjects).Scan(&id, &manages)
	if errors.Is(err, pgx.ErrNoRows) {
		err = missingProject
	}
	return id, manages, err
}

// projectUse says what the files of one project use and may use.
func (s *Service) projectUse(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, manages, err := s.project(r, u)
	if err != nil {
		return err
	}
	if !manages {
		return managersOnly
	}
	own, fallback, err := limits(r.Context(), s.DB, u.AccountID, id)
	if err != nil {
		return err
	}
	found, err := uses(r.Context(), s.DB, u.AccountID, "AND p.id = $2", id)
	if err != nil {
		return err
	}
	if len(found) == 0 {
		return missingProject
	}
	out := api.FileUse{Used: found[0].Used, Limit: own, Own: own != nil}
	if !out.Own {
		out.Limit = fallback
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

// setProjectLimit changes the limit of one project. With null the default
// applies again.
func (s *Service) setProjectLimit(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return adminsOnly
	}
	limit, err := readLimit(w, r)
	if err != nil {
		return err
	}
	id, _, err := s.project(r, u)
	if err != nil {
		return err
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		// Like every change to a project. An upload that is being shown right now
		// has the old limit, and this waits for it.
		if _, err := access.Require(ctx, tx, u.AccountID, id, access.Administer); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, u.AccountID, "api"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "UPDATE projects SET file_limit = $2 WHERE id = $1", id, limit)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
