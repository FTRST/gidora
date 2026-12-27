// Package versions manages what a project ships, such as "2.0", with dates and an
// order. What issues do with them is in the package issues.
package versions

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/oapi-codegen/runtime/types"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
)

// Version is something that a project ships or has shipped.
type Version struct {
	ID, ProjectID      int64
	ProjectKey         string
	Name, Description  string
	Start, Release     *time.Time // days
	Released, Archived bool
	overdue            bool
}

// ErrMissing also answers for a version of a project that the reader can't see.
var ErrMissing = httpapi.Fail(http.StatusNotFound, "The version was not found.")

// Read returns the visible versions for which where is true, in the order of their
// project. The caller writes where, about versions v, with parameters from $2.
func Read(ctx context.Context, db metadata.Querier, viewer, where string, args ...any) ([]Version, error) {
	rows, err := db.Query(ctx, `SELECT v.id, v.project_id, p.key, v.name, v.description, v.start_date, v.release_date, v.released, v.archived,
			coalesce(NOT v.released AND NOT v.archived AND v.release_date < (now() AT TIME ZONE 'UTC')::date, false)
		FROM versions v JOIN projects p ON p.id = v.project_id
		WHERE p.id IN (SELECT visible_projects($1)) AND (`+where+`)
		ORDER BY v.project_id, v.position, v.id`, append([]any{viewer}, args...)...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (v Version, err error) {
		return v, row.Scan(&v.ID, &v.ProjectID, &v.ProjectKey, &v.Name, &v.Description, &v.Start, &v.Release, &v.Released, &v.Archived, &v.overdue)
	})
}

// Find returns the visible version with the ID in text.
func Find(ctx context.Context, db metadata.Querier, viewer, text string) (Version, error) {
	id, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return Version{}, ErrMissing
	}
	found, err := Read(ctx, db, viewer, "v.id = $2", id)
	if err != nil {
		return Version{}, err
	}
	if len(found) == 0 {
		return Version{}, ErrMissing
	}
	return found[0], nil
}

const path = "/rest/api/3/version"

// Self is the address of the version.
func Self(origin string, id int64) string {
	return origin + path + "/" + strconv.FormatInt(id, 10)
}

// Named returns the ID at the end of the address of a version, or nothing. The
// host can differ, because a server can have several names.
func Named(address string) string {
	_, id, _ := strings.Cut(address, path+"/")
	if _, err := strconv.ParseInt(id, 10, 64); err != nil {
		return ""
	}
	return id
}

// Key names v in lists of an issue.
func (v Version) Key() (int64, string) { return v.ID, v.Name }

// Short is what issues say about v.
func (v Version) Short(origin string) api.Version {
	out := api.Version{Self: new(Self(origin, v.ID)), Id: new(strconv.FormatInt(v.ID, 10)), Name: &v.Name, Description: &v.Description,
		Archived: &v.Archived, Released: &v.Released}
	out.ReleaseDate = day(v.Release)
	return out
}

// API also has the project and the other dates.
func (v Version) API(origin string) api.Version {
	out := v.Short(origin)
	out.ProjectId, out.StartDate, out.Overdue = &v.ProjectID, day(v.Start), &v.overdue
	return out
}

func day(t *time.Time) *types.Date {
	if t == nil {
		return nil
	}
	return &types.Date{Time: *t}
}

// progress says how many visible issues with a version have each category of status.
type progress map[metadata.Category]int64

func (p progress) total() (n int64) {
	for _, count := range p {
		n += count
	}
	return n
}

func (p progress) api() *api.VersionIssuesStatus {
	known := p[metadata.ToDo] + p[metadata.InProgress] + p[metadata.Finished]
	return &api.VersionIssuesStatus{ToDo: new(p[metadata.ToDo]), InProgress: new(p[metadata.InProgress]), Done: new(p[metadata.Finished]), Unmapped: new(p.total() - known)}
}

// counts returns the visible issues that the versions fix, or that affect them.
func counts(ctx context.Context, db metadata.Querier, viewer string, fixes bool, all ...Version) (map[int64]progress, error) {
	ids, out := make([]int64, len(all)), map[int64]progress{}
	for n, v := range all {
		ids[n], out[v.ID] = v.ID, progress{}
	}
	rows, err := db.Query(ctx, `SELECT iv.version_id, st.category::text, count(*)
		FROM issue_versions iv JOIN issues i ON i.id = iv.issue_id JOIN statuses st ON st.id = i.status_id
		WHERE iv.version_id = ANY($2) AND iv.fixes = $3 AND `+access.InProject("i")+` AND `+access.VisibleIssue("i", "$1")+` GROUP BY 1, 2`, viewer, ids, fixes)
	if err != nil {
		return nil, err
	}
	var id, n int64
	var category metadata.Category
	_, err = pgx.ForEachRow(rows, []any{&id, &category, &n}, func() error { out[id][category] = n; return nil })
	return out, err
}

// place puts the version id of a project after the one that the request names, or one
// place earlier or later, first or last. The caller has locked the project.
func place(ctx context.Context, tx pgx.Tx, viewer string, v Version, in api.VersionMoveBean) error {
	all, err := Read(ctx, tx, viewer, "v.project_id = $2", v.ProjectID)
	if err != nil {
		return err
	}
	at := func(id int64) int { return slices.IndexFunc(all, func(o Version) bool { return o.ID == id }) }
	from := at(v.ID)
	all = slices.Delete(all, from, from+1)
	to := from
	if in.After != nil {
		id, _ := strconv.ParseInt(Named(*in.After), 10, 64)
		if to = at(id) + 1; to == 0 {
			return ErrMissing
		}
	} else {
		switch *in.Position {
		case api.VersionMoveBeanPositionEarlier:
			to = max(from-1, 0)
		case api.VersionMoveBeanPositionLater:
			to = min(from+1, len(all))
		case api.VersionMoveBeanPositionFirst:
			to = 0
		case api.VersionMoveBeanPositionLast:
			to = len(all)
		}
	}
	ids := make([]int64, 0, len(all)+1)
	for _, o := range slices.Insert(all, to, v) {
		ids = append(ids, o.ID)
	}
	_, err = tx.Exec(ctx, "UPDATE versions v SET position = o.place FROM unnest($1::bigint[]) WITH ORDINALITY AS o(id, place) WHERE v.id = o.id", ids)
	return err
}
