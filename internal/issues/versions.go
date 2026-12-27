package issues

import (
	"context"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/versions"
)

const badVersion = "Choose versions of this project that aren't archived."

// settleVersions makes the changes. The caller has locked the project, so the
// versions stay as they are until the end of the transaction.
func (i *issue) settleVersions(ctx context.Context, tx pgx.Tx, u auth.User) error {
	if !i.changesList("versions", "fixVersions") {
		return nil
	}
	offered, err := versions.Read(ctx, tx, u.AccountID, "v.project_id = $2", i.projectID)
	if err != nil {
		return err
	}
	errs := map[string]string{}
	for field, list := range map[string]*[]versions.Version{"versions": &i.versions, "fixVersions": &i.fixVersions} {
		chosen, ok := settleList(i, field, *list, offered, func(v versions.Version) bool { return v.Archived })
		if !ok {
			errs[field] = badVersion
		}
		*list = chosen
	}
	return invalid(errs)
}

// saveVersions stores what changed from before, and returns it for the history.
func (i issue) saveVersions(ctx context.Context, tx pgx.Tx, before issue) ([]Change, error) {
	var all []Change
	for _, list := range []struct {
		field         string
		fixes         bool
		before, after []versions.Version
	}{{"versions", false, before.versions, i.versions}, {"fixVersions", true, before.fixVersions, i.fixVersions}} {
		gone, fresh, changes := compareLists(list.field, list.before, list.after)
		all = append(all, changes...)
		if len(gone) > 0 {
			if _, err := tx.Exec(ctx, "DELETE FROM issue_versions WHERE issue_id = $1 AND fixes = $2 AND version_id = ANY($3)", i.id, list.fixes, gone); err != nil {
				return nil, err
			}
		}
		if len(fresh) > 0 {
			if _, err := tx.Exec(ctx, "INSERT INTO issue_versions (issue_id, fixes, version_id) SELECT $1, $2, unnest($3::bigint[])", i.id, list.fixes, fresh); err != nil {
				return nil, err
			}
		}
	}
	return all, nil
}

// issueVersions are the versions that affect an issue, and those that fix it.
type issueVersions struct{ affected, fixing []versions.Version }

// versionsOf returns the versions of issues that the viewer can see, in the order of
// the project.
func versionsOf(ctx context.Context, db metadata.Querier, viewer auth.User, found []issue) (map[int64]issueVersions, error) {
	rows, err := db.Query(ctx, `SELECT iv.issue_id, iv.fixes, v.id, v.name, v.description, v.archived, v.released, v.release_date
		FROM issue_versions iv JOIN versions v ON v.id = iv.version_id
		WHERE iv.issue_id = ANY($1) AND v.project_id IN (SELECT visible_projects($2))
		ORDER BY v.position, v.id`, idsOf(found), viewer.AccountID)
	if err != nil {
		return nil, err
	}
	out := map[int64]issueVersions{}
	for rows.Next() {
		var id int64
		var fixes bool
		var v versions.Version
		if err := rows.Scan(&id, &fixes, &v.ID, &v.Name, &v.Description, &v.Archived, &v.Released, &v.Release); err != nil {
			return nil, err
		}
		has := out[id]
		if fixes {
			has.fixing = append(has.fixing, v)
		} else {
			has.affected = append(has.affected, v)
		}
		out[id] = has
	}
	return out, rows.Err()
}

func versionsAPI(list []versions.Version, origin string) *[]api.Version {
	out := make([]api.Version, len(list))
	for n, v := range list {
		out[n] = v.Short(origin)
	}
	return &out
}

// VersionRoutes adds the operations on versions that can also change issues. They
// change those that the caller can't see too, and say nothing about them.
func (s *Service) VersionRoutes(mux *http.ServeMux) {
	const one = "/rest/api/3/version/{id}"
	mux.HandleFunc("PUT "+one, s.Auth.Require(s.updateVersion))
	mux.HandleFunc("PUT "+one+"/mergeto/{moveIssuesTo}", s.Auth.Require(s.mergeVersion))
	mux.HandleFunc("POST "+one+"/removeAndSwap", s.Auth.Require(s.removeVersion))
}

func (s *Service) updateVersion(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ctx, id := r.Context(), r.PathValue("id")
	if _, err := versions.Find(ctx, s.DB, u.AccountID, id); err != nil {
		return err
	}
	in, err := versions.ReadInput(w, r)
	if err != nil {
		return err
	}
	var out versions.Version
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		before, err := versions.Lock(ctx, tx, u.AccountID, id)
		if err != nil {
			return err
		}
		if out, err = versions.Update(ctx, tx, u.AccountID, before, in); err != nil {
			return err
		}
		// Releasing again changes nothing.
		if in.MoveUnfixedIssuesTo == nil || *in.MoveUnfixedIssuesTo == "" || before.Released && out.Released {
			return nil
		}
		wrong := func(message string) error { return httpapi.Invalid(map[string]string{"moveUnfixedIssuesTo": message}) }
		if !out.Released {
			return wrong("Issues move only when the version is released.")
		}
		next, err := replacement(ctx, tx, u, out, versions.Named(*in.MoveUnfixedIssuesTo))
		if err != nil {
			return err
		}
		if next.ID == 0 || next.Released {
			return wrong("Send the address of another version of the project that isn't released or archived.")
		}
		return replaceVersion(ctx, tx, u, out, &next, true, true)
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out.API(s.Auth.Origin(r)))
	return nil
}

// replacement returns the version that issues can get in place of v, or one without
// an ID if the named one doesn't fit or can't be seen.
func replacement(ctx context.Context, tx pgx.Tx, u auth.User, v versions.Version, id string) (versions.Version, error) {
	found, err := versions.Read(ctx, tx, u.AccountID, "v.id::text = $2 AND v.project_id = $3 AND v.id <> $4 AND NOT v.archived", id, v.ProjectID, v.ID)
	if err != nil || len(found) == 0 {
		return versions.Version{}, err
	}
	return found[0], nil
}

// replaceVersion takes a version away from all issues that it fixes or that affect it,
// or only from those that aren't finished. They get next instead, if there is one.
// The caller has locked the project.
func replaceVersion(ctx context.Context, tx pgx.Tx, u auth.User, old versions.Version, next *versions.Version, fixes, unfinished bool) error {
	if err := access.Upkeep(ctx, tx); err != nil {
		return err
	}
	had, err := issueIDs(tx.Query(ctx, `DELETE FROM issue_versions iv USING issues i JOIN statuses st ON st.id = i.status_id
		WHERE i.id = iv.issue_id AND i.project_id IN (SELECT visible_projects($1)) AND iv.version_id = $2 AND iv.fixes = $3
			AND NOT ($4 AND st.category = 'done') RETURNING iv.issue_id`, u.AccountID, old.ID, fixes, unfinished))
	if err != nil {
		return err
	}
	var moved []int64
	var to listed
	if next != nil {
		to = *next
		moved, err = issueIDs(tx.Query(ctx, `INSERT INTO issue_versions (issue_id, fixes, version_id)
			SELECT unnest($1::bigint[]), $2, $3 ON CONFLICT DO NOTHING RETURNING issue_id`, had, fixes, next.ID))
		if err != nil {
			return err
		}
	}
	field := "versions"
	if fixes {
		field = "fixVersions"
	}
	return recordReplaced(ctx, tx, u, field, had, moved, old, to)
}

// deleteVersion gives the issues other versions, if there are some, and deletes old.
func deleteVersion(ctx context.Context, tx pgx.Tx, u auth.User, old versions.Version, fixing, affected *versions.Version) error {
	if err := replaceVersion(ctx, tx, u, old, fixing, true, false); err != nil {
		return err
	}
	if err := replaceVersion(ctx, tx, u, old, affected, false, false); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "DELETE FROM versions WHERE id = $1", old.ID)
	return err
}

func (s *Service) mergeVersion(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ctx := r.Context()
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		old, err := versions.Lock(ctx, tx, u.AccountID, r.PathValue("id"))
		if err != nil {
			return err
		}
		if _, err := versions.Find(ctx, tx, u.AccountID, r.PathValue("moveIssuesTo")); err != nil {
			return err
		}
		next, err := replacement(ctx, tx, u, old, r.PathValue("moveIssuesTo"))
		if err != nil {
			return err
		}
		if next.ID == 0 {
			return httpapi.Fail(http.StatusBadRequest, badReplacement)
		}
		return deleteVersion(ctx, tx, u, old, &next, &next)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

const badReplacement = "Choose another version of the project that isn't archived."

func (s *Service) removeVersion(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ctx := r.Context()
	if _, err := versions.Find(ctx, s.DB, u.AccountID, r.PathValue("id")); err != nil {
		return err
	}
	in, err := httpapi.Read[api.DeleteAndReplaceVersionBean](w, r)
	if err != nil {
		return err
	}
	if in.CustomFieldReplacementList != nil && len(*in.CustomFieldReplacementList) > 0 {
		return httpapi.Invalid(map[string]string{"customFieldReplacementList": "There are no custom fields with versions."})
	}
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		old, err := versions.Lock(ctx, tx, u.AccountID, r.PathValue("id"))
		if err != nil {
			return err
		}
		errs := map[string]string{}
		other := func(field string, id *int64) (*versions.Version, error) {
			if id == nil {
				return nil, nil
			}
			next, err := replacement(ctx, tx, u, old, strconv.FormatInt(*id, 10))
			if next.ID == 0 {
				errs[field] = badReplacement
			}
			return &next, err
		}
		fixing, err := other("moveFixIssuesTo", in.MoveFixIssuesTo)
		if err != nil {
			return err
		}
		affected, err := other("moveAffectedIssuesTo", in.MoveAffectedIssuesTo)
		if err != nil {
			return err
		}
		if err := invalid(errs); err != nil {
			return err
		}
		return deleteVersion(ctx, tx, u, old, fixing, affected)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
