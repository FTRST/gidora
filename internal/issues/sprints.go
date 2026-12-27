package issues

import (
	"context"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
)

// Sprint is one sprint of a project. All its boards share it. BoardID is the one
// on which it was created, or the first one of the project if that is gone.
type Sprint struct {
	ID, ProjectID, BoardID int64
	State                  api.SprintState
	Name, Goal             string
	Start, End, Completed  *time.Time
}

const sprintColumns = "s.id, s.project_id, coalesce(s.board_id, (SELECT min(b.id) FROM boards b WHERE b.project_id = s.project_id)), s.state::text, s.name, s.goal, s.start_at, s.end_at, s.completed_at"

// SprintOrder sorts the sprints s of a project.
const SprintOrder = "coalesce(s.position, s.id), s.id"

// ReadSprints returns the sprints that viewer can see. rest continues the WHERE
// clause, and its own arguments start at $2.
func ReadSprints(ctx context.Context, db metadata.Querier, viewer auth.User, rest string, args ...any) ([]Sprint, error) {
	rows, err := db.Query(ctx, "SELECT "+sprintColumns+` FROM sprints s JOIN projects p ON p.id = s.project_id
		WHERE s.project_id IN (SELECT visible_projects($1)) `+rest, append([]any{viewer.AccountID}, args...)...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Sprint])
}

// API returns the sprint in the API's format.
func (s Sprint) API(origin string) api.Sprint {
	when := func(t *time.Time) *string {
		if t == nil {
			return nil
		}
		text := t.UTC().Format("2006-01-02T15:04:05.000Z07:00")
		return &text
	}
	return api.Sprint{
		Id: s.ID, Self: origin + "/rest/agile/1.0/sprint/" + strconv.FormatInt(s.ID, 10), State: s.State,
		Name: s.Name, Goal: s.Goal, OriginBoardId: s.BoardID,
		StartDate: when(s.Start), EndDate: when(s.End), CompleteDate: when(s.Completed),
	}
}

// sprintsOf returns the sprint that each issue is in and the closed ones it was in.
func sprintsOf(ctx context.Context, db metadata.Querier, viewer auth.User, found []issue) (map[int64][]Sprint, error) {
	ids := []int64{}
	for _, i := range found {
		if i.hasSprints {
			ids = append(ids, i.id)
		}
	}
	out := map[int64][]Sprint{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := db.Query(ctx, "SELECT i.id, "+sprintColumns+` FROM issues i JOIN projects p ON p.id = i.project_id
		JOIN sprints s ON s.project_id = i.project_id AND (s.id = i.sprint_id
			OR EXISTS (SELECT 1 FROM sprint_issues m WHERE m.issue_id = i.id AND m.sprint_id = s.id))
		WHERE `+access.VisibleIssue("i", "$1")+` AND i.id = ANY($2) ORDER BY s.completed_at, s.id`, viewer.AccountID, ids)
	if err != nil {
		return nil, err
	}
	type member struct {
		Issue int64
		Sprint
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[member])
	for _, m := range all {
		out[m.Issue] = append(out[m.Issue], m.Sprint)
	}
	return out, err
}

// Place is one of the lists that an issue can be in: a sprint, the backlog or,
// if it's empty, the board.
type Place struct {
	Sprint  int64
	Backlog bool
	// Statuses limits a page to issues with one of them. Nil means any.
	Statuses []int64
	// Epic limits a page to the issues of one, wherever they are. Zero means any.
	Epic int64
	// Issue limits a page to one issue. Zero means any.
	Issue int64
	// Filter returns one more condition for a page and its arguments. Their numbers
	// go on after that of the viewer and as many others as it is told.
	Filter func(others int) (string, []any, error)
}

// leftOut is true for a finished issue that the backlog of a board with sprints
// leaves out: one that a closed sprint finished, or any if the project says so.
// It needs the names i, p and st of List.
const leftOut = `(st.category = 'done' AND (p.backlog_without_finished OR EXISTS (
	SELECT 1 FROM sprint_issues m WHERE m.issue_id = i.id AND m.finished)))`

// filter returns the condition for the issues of a place. Its argument is $3.
func (p Place) filter(ctx context.Context, db metadata.Querier, viewer auth.User, project int64) (string, any, error) {
	if p.Epic != 0 {
		return " AND i.parent_id = $3", p.Epic, nil
	}
	if p.Sprint != 0 {
		// Only one of the two has rows, depending on whether it's closed.
		return " AND NOT " + Follows("i") + ` AND (i.sprint_id = $3 OR i.id IN (SELECT issue_id FROM sprint_issues WHERE sprint_id = $3))`, p.Sprint, nil
	}
	sprints, err := ReadSprints(ctx, db, viewer, "AND s.project_id = $2 ORDER BY s.state = 'active' DESC LIMIT 1", project)
	switch {
	case err != nil:
		return "", nil, err
	case len(sprints) == 0 && !p.Backlog:
		return " AND i.in_backlog = $3", false, nil
	case len(sprints) == 0:
		return " AND i.in_backlog = $3 AND NOT " + Follows("i"), true, nil
	case p.Backlog:
		return " AND NOT " + Follows("i") + " AND i.sprint_id IS NULL AND $3 AND NOT " + leftOut, true, nil
	case sprints[0].State != api.SprintStateActive:
		return " AND $3", false, nil
	}
	return " AND i.sprint_id = $3", sprints[0].ID, nil
}

// target finds the sprint that issues move to, or none for the backlog and for
// a board without sprints. The lock makes a serializable transaction start again
// if the sprint changed after its snapshot.
func (p Place) target(ctx context.Context, tx pgx.Tx, viewer auth.User, project int64) (sprint *Sprint, hasSprints bool, err error) {
	if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM sprints WHERE project_id = $1 AND project_id IN (SELECT visible_projects($2)))",
		project, viewer.AccountID).Scan(&hasSprints); err != nil {
		return nil, false, err
	}
	if p.Backlog || p.Sprint == 0 && !hasSprints {
		return nil, hasSprints, nil
	}
	found, err := ReadSprints(ctx, tx, viewer, "AND s.project_id = $2 AND (s.id = $3 OR $3 = 0 AND s.state = 'active') FOR SHARE OF s", project, p.Sprint)
	switch {
	case err != nil:
		return nil, false, err
	case len(found) == 0 && p.Sprint == 0:
		return nil, false, httpapi.Fail(400, "The board shows the active sprint, and there is none. Start a sprint first.")
	case len(found) == 0:
		return nil, false, ErrNoSprint
	case found[0].State == api.SprintStateClosed:
		return nil, false, errClosedSprint
	}
	return &found[0], true, nil
}

var errClosedSprint = httpapi.Fail(400, "A closed sprint can't take issues.")

// ErrNoSprint is also the answer for a sprint that the viewer can't see.
var ErrNoSprint = httpapi.Fail(404, "The sprint was not found.")

func sprintChange(from, to *Sprint) Change {
	c := Change{Field: "sprint"}
	if from != nil {
		c.From, c.FromText = strconv.FormatInt(from.ID, 10), from.Name
	}
	if to != nil {
		c.To, c.ToText = strconv.FormatInt(to.ID, 10), to.Name
	}
	return c
}

// EmptySprint moves the issues of an active or future sprint to another one, or
// to the backlog if to is nil. The project must be locked. The database takes the
// sub-tasks along.
func EmptySprint(ctx context.Context, tx pgx.Tx, u auth.User, from Sprint, to *Sprint) error {
	var target *int64
	if to != nil {
		target = &to.ID
	}
	rows, err := tx.Query(ctx, `UPDATE issues i SET sprint_id = $3, in_backlog = $3::bigint IS NULL AND st.category = 'new', updated_at = clock_timestamp()
		FROM statuses st WHERE st.id = i.status_id AND i.sprint_id = $2 AND NOT `+Follows("i")+` AND i.project_id IN (SELECT visible_projects($1)) RETURNING i.id`,
		u.AccountID, from.ID, target)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	_, err = RecordAll(ctx, tx, ids, u, sprintChange(&from, to))
	return err
}
