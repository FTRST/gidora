// Package resolutions lets administrators manage the resolutions of issues.
package resolutions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/workflows"
)

type service struct{ *auth.Service }

// Routes adds the operations. The search is with the other lists, in metadata.
func Routes(mux *http.ServeMux, accounts *auth.Service) {
	s := service{accounts}
	const path = "/rest/api/3/resolution"
	mux.HandleFunc("POST "+path, accounts.Require(s.create))
	mux.HandleFunc("PUT "+path+"/default", accounts.Require(s.setDefault))
	mux.HandleFunc("PUT "+path+"/move", accounts.Require(s.move))
	mux.HandleFunc("GET "+path+"/{id}", accounts.Require(s.get))
	mux.HandleFunc("PUT "+path+"/{id}", accounts.Require(s.update))
	mux.HandleFunc("DELETE "+path+"/{id}", accounts.Require(s.remove))
}

var (
	adminsOnly = httpapi.Fail(http.StatusForbidden, "Only server administrators can manage resolutions.")
	missing    = httpapi.Fail(http.StatusNotFound, "The resolution was not found.")
	nameTaken  = httpapi.Invalid(map[string]string{"name": "Another resolution has this name."})
)

func (s service) get(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	all, err := metadata.ReadResolutions(r.Context(), s.DB)
	if err != nil {
		return err
	}
	found, ok := metadata.FindResolution(all, r.PathValue("id"), "")
	if !ok {
		return missing
	}
	httpapi.JSON(w, http.StatusOK, metadata.ResolutionAPI(found.Entry, s.Origin(r)))
	return nil
}

// change runs do for an administrator, with the list locked.
func (s service) change(ctx context.Context, u auth.User, do func(tx pgx.Tx, all []metadata.Resolution) error) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, u.AccountID, "api"); err != nil {
			return err
		}
		if err := administrator(ctx, tx, u); err != nil {
			return err
		}
		all, err := metadata.LockResolutions(ctx, tx, true)
		if err != nil {
			return err
		}
		return do(tx, all)
	})
}

func administrator(ctx context.Context, tx pgx.Tx, u auth.User) error {
	var admin bool
	if err := tx.QueryRow(ctx, "SELECT active AND administrator FROM users WHERE account_id = $1 FOR SHARE", u.AccountID).Scan(&admin); err != nil {
		return err
	}
	if !access.Administer.Allows(admin, nil) {
		return adminsOnly
	}
	return nil
}

type details struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
}

// decode reads a request of an administrator, and refuses what it doesn't know.
func decode[T any](w http.ResponseWriter, r *http.Request, u auth.User) (in T, err error) {
	if !access.Administer.Allows(u.Administrator, nil) {
		return in, adminsOnly
	}
	body, err := httpapi.Read[json.RawMessage](w, r)
	if err != nil {
		return in, err
	}
	strict := json.NewDecoder(bytes.NewReader(body))
	strict.DisallowUnknownFields()
	if err := strict.Decode(&in); err != nil {
		return in, httpapi.Fail(http.StatusBadRequest, "The request has a field that isn't supported here, or a value of the wrong type.")
	}
	return in, nil
}

// read returns the name and description, without the spaces around them.
func read(w http.ResponseWriter, r *http.Request, u auth.User) (in details, err error) {
	if in, err = decode[details](w, r, u); err != nil {
		return in, err
	}
	errs := map[string]string{}
	in.Name = strings.TrimSpace(in.Name)
	if n := utf8.RuneCountInString(in.Name); n == 0 || n > 60 || strings.ContainsAny(in.Name, "\r\n\x00") {
		errs["name"] = "Use a name of 1 to 60 characters on one line."
	}
	if in.Description != nil {
		*in.Description = strings.TrimSpace(*in.Description)
		if utf8.RuneCountInString(*in.Description) > 255 || strings.ContainsRune(*in.Description, 0) {
			errs["description"] = "The description can have at most 255 characters."
		}
	}
	if len(errs) > 0 {
		return in, httpapi.Invalid(errs)
	}
	return in, nil
}

func saved(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == "resolutions_name" {
		return nameTaken
	}
	return err
}

func (s service) create(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := read(w, r, u)
	if err != nil {
		return err
	}
	var id string
	err = s.change(r.Context(), u, func(tx pgx.Tx, _ []metadata.Resolution) error {
		return saved(tx.QueryRow(r.Context(), `INSERT INTO resolutions (name, description, position)
			SELECT $1, coalesce($2, ''), max(position) + 1 FROM resolutions RETURNING id::text`, in.Name, in.Description).Scan(&id))
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusCreated, api.ResolutionId{Id: &id})
	return nil
}

// update keeps the description if the request has none.
func (s service) update(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := read(w, r, u)
	if err != nil {
		return err
	}
	err = s.change(r.Context(), u, func(tx pgx.Tx, _ []metadata.Resolution) error {
		tag, err := tx.Exec(r.Context(), "UPDATE resolutions SET name = $2, description = coalesce($3, description) WHERE id::text = $1",
			r.PathValue("id"), in.Name, in.Description)
		if err == nil && tag.RowsAffected() == 0 {
			return missing
		}
		return saved(err)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s service) setDefault(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := decode[struct {
		ID *string `json:"id"`
	}](w, r, u)
	if err != nil {
		return err
	}
	err = s.change(r.Context(), u, func(tx pgx.Tx, all []metadata.Resolution) error {
		if in.ID == nil || *in.ID == "" {
			return httpapi.Invalid(map[string]string{"id": "Choose a resolution. Finished issues always need a default."})
		}
		next, ok := metadata.FindResolution(all, *in.ID, "")
		if !ok {
			return missing
		}
		return makeDefault(r.Context(), tx, next.ID)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// makeDefault takes two steps, because an index allows only one default at any time.
func makeDefault(ctx context.Context, tx pgx.Tx, id int) error {
	if _, err := tx.Exec(ctx, "UPDATE resolutions SET is_default = false WHERE is_default"); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "UPDATE resolutions SET is_default = true WHERE id = $1", id)
	return err
}

func (s service) move(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := decode[struct {
		IDs      []string `json:"ids"`
		After    *string  `json:"after"`
		Position *string  `json:"position"`
	}](w, r, u)
	if err != nil {
		return err
	}
	err = s.change(r.Context(), u, func(tx pgx.Tx, all []metadata.Resolution) error {
		order := make([]string, len(all))
		for n, e := range all {
			order[n] = strconv.Itoa(e.ID)
		}
		if len(in.IDs) == 0 || (in.After == nil) == (in.Position == nil) {
			return httpapi.Fail(http.StatusBadRequest, "Send ids, and either after or position.")
		}
		seen := map[string]bool{}
		for _, id := range in.IDs {
			if seen[id] || in.After != nil && id == *in.After {
				return httpapi.Invalid(map[string]string{"ids": "Send each ID once, and not the one in after."})
			}
			if !slices.Contains(order, id) {
				return missing
			}
			seen[id] = true
		}
		order = slices.DeleteFunc(order, func(id string) bool { return seen[id] })
		at := 0
		switch {
		case in.After != nil:
			at = slices.Index(order, *in.After) + 1
			if at == 0 {
				return missing
			}
		case *in.Position == "Last":
			at = len(order)
		case *in.Position != "First":
			return httpapi.Invalid(map[string]string{"position": "Use First or Last."})
		}
		_, err := tx.Exec(r.Context(), `UPDATE resolutions r SET position = o.n
			FROM unnest($1::text[]) WITH ORDINALITY AS o(id, n) WHERE r.id::text = o.id`, slices.Insert(order, at, in.IDs...))
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// remove gives the issues with a resolution another one, and then deletes it.
func (s service) remove(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ctx := r.Context()
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, u.AccountID, "api"); err != nil {
			return err
		}
		// This changes issues in any project. The order is that of a workflow change.
		if err := workflows.LockChanges(ctx, tx); err != nil {
			return err
		}
		if err := administrator(ctx, tx, u); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT FROM projects WHERE id IN (SELECT visible_projects($1)) ORDER BY id FOR UPDATE", u.AccountID); err != nil {
			return err
		}
		all, err := metadata.LockResolutions(ctx, tx, true)
		if err != nil {
			return err
		}
		old, ok := metadata.FindResolution(all, r.PathValue("id"), "")
		if !ok {
			return missing
		}
		with := r.URL.Query().Get("replaceWith")
		next, ok := metadata.FindResolution(all, with, "")
		if with == "" || !ok || next.ID == old.ID {
			return httpapi.Invalid(map[string]string{"replaceWith": "Choose another resolution for the issues that have this one."})
		}
		if err := access.InTrash(ctx, tx, `EXISTS (SELECT 1 FROM issue_resolutions r JOIN issues i ON i.id = r.issue_id
			WHERE i.project_id = p.id AND r.resolution_id = $1)`, old.ID); err != nil {
			return err
		}
		if err := access.Upkeep(ctx, tx); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "UPDATE issue_resolutions SET resolution_id = $2 WHERE resolution_id = $1 RETURNING issue_id", old.ID, next.ID)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return err
		}
		if err := issues.Touch(ctx, tx, u, ids, issues.ResolutionChange(old.Entry, next.Entry)); err != nil {
			return err
		}
		if old.Default {
			if err := makeDefault(ctx, tx, next.ID); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, "DELETE FROM resolutions WHERE id = $1", old.ID)
		return err
	})
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	httpapi.JSON(w, http.StatusSeeOther, api.TaskProgressBeanObject{
		Id: r.PathValue("id"), Self: s.Origin(r) + r.URL.Path, Status: "COMPLETE",
		Submitted: now, LastUpdate: now, Finished: &now, Progress: 100,
	})
	return nil
}
