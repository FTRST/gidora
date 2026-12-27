package issues

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
)

const rankStep int64 = 1_000_000_000

// InitialRank leaves room between consecutive issues.
func InitialRank(number int) int64 { return int64(number) * rankStep }

type rankResult struct {
	Issue  string `json:"issue"`
	Status int    `json:"status"`
}

func (s *Service) rank(w http.ResponseWriter, r *http.Request, u auth.User) error {
	return s.Move(w, r, u, 0, Place{})
}

// Move shares one order and transaction with ranking. A zero project ID
// takes the project from the anchor, or the first issue for a backlog move.
func (s *Service) Move(w http.ResponseWriter, r *http.Request, u auth.User, projectID int64, place Place) error {
	body, err := httpapi.Read[json.RawMessage](w, r)
	if err != nil {
		return err
	}
	var in api.RankIssuesJSONBody
	var fields map[string]json.RawMessage
	if r.URL.RawQuery != "" || json.Unmarshal(body, &fields) != nil || json.Unmarshal(body, &in) != nil ||
		fields["issues"] == nil || in.Issues == nil || len(*in.Issues) < 1 || len(*in.Issues) > 50 || slices.Contains(*in.Issues, "") {
		return httpapi.Fail(http.StatusBadRequest, "Send 1 to 50 nonempty issue IDs or keys.")
	}
	anchor := in.RankBeforeIssue
	if anchor == nil {
		anchor = in.RankAfterIssue
	}
	withoutBoard := projectID == 0 && place.Backlog
	if withoutBoard && len(fields) != 1 {
		return httpapi.Fail(400, "Send only issues.")
	}
	for _, key := range *in.Issues {
		if strings.ContainsRune(key, 0) {
			return httpapi.Fail(400, "Invalid issue key.")
		}
	}
	onlyMove := (projectID != 0 || withoutBoard) && len(fields) == 1
	ranked := len(fields) == 2 && (fields["rankBeforeIssue"] != nil || fields["rankAfterIssue"] != nil)
	if !onlyMove && (!ranked || anchor == nil || *anchor == "") {
		return httpapi.Fail(http.StatusBadRequest, "Use either rankBeforeIssue or rankAfterIssue for ranking.")
	}
	ctx := r.Context()
	var results []rankResult
	// Retry the entire read and write on a serialization failure or deadlock.
	for {
		err = pgx.BeginTxFunc(ctx, s.DB, pgx.TxOptions{IsoLevel: pgx.Serializable}, func(tx pgx.Tx) error {
			var at issue
			project := projectID
			if withoutBoard {
				first, err := findNamed(ctx, tx, u, (*in.Issues)[0])
				if err != nil {
					return err
				}
				project = first.projectID
			}
			if anchor != nil {
				var err error
				at, err = findNamed(ctx, tx, u, *anchor)
				if err != nil {
					return err
				}
				if project != 0 && project != at.projectID {
					return httpapi.Fail(http.StatusBadRequest, "Choose an anchor in this project.")
				}
				project = at.projectID
				// Other issues go before or after a whole family.
				if at.follows() {
					at.id = *at.parent
				}
				first, last, err := familyRanks(ctx, tx, u, at.id, 0)
				if err != nil {
					return err
				}
				if at.rank = first; in.RankAfterIssue != nil {
					at.rank = last
				}
			}
			if _, err := access.Require(ctx, tx, u.AccountID, project, access.ScheduleIssues); err != nil {
				return err
			}
			if err := lockWorkflow(ctx, tx, u, project); err != nil {
				return err
			}
			// A concurrent category update may leave the issue itself untouched.
			// Force a serializable retry if this snapshot predates that change.
			if place.Backlog {
				if _, err := tx.Exec(ctx, `SELECT FROM statuses s JOIN workflow_statuses ws ON ws.status_id = s.id
                    JOIN projects p ON ws.workflow_id IN (SELECT workflow_id FROM scheme_workflows WHERE scheme_id=p.workflow_scheme_id)
                    WHERE p.id = $1 AND p.id IN (SELECT visible_projects($2)) FOR SHARE OF s`, project, u.AccountID); err != nil {
					return err
				}
			}
			var sprint *Sprint
			var hasSprints bool
			if projectID != 0 || withoutBoard {
				var err error
				if sprint, hasSprints, err = place.target(ctx, tx, u, project); err != nil {
					return err
				}
			}
			if anchor != nil && at.archived.at != nil {
				return httpapi.Archived
			}
			ids := []int64{}
			var moving []issue
			results = nil
			for _, key := range *in.Issues {
				i, err := findNamed(ctx, tx, u, key)
				if !withoutBoard && errors.Is(err, errNotFound) {
					results = append(results, rankResult{key, http.StatusNotFound})
					continue
				}
				if err != nil {
					return err
				}
				if i.projectID != project || i.id == at.id || slices.Contains(ids, i.id) {
					return httpapi.Fail(http.StatusBadRequest, "Choose distinct issues in the same project.")
				}
				if i.archived.at != nil {
					return httpapi.Archived
				}
				if i.follows() {
					return httpapi.Invalid(map[string]string{"issues": "A sub-task stays with its parent. Move the parent instead."})
				}
				moving = append(moving, i)
				ids = append(ids, i.id)
				results = append(results, rankResult{key, http.StatusNoContent})
			}
			// Take issue locks in ID order. Keep ids in request order for ranking.
			slices.SortFunc(moving, func(a, b issue) int { return cmp.Compare(a.id, b.id) })
			for _, i := range moving {
				var err error
				if hasSprints {
					err = setSprint(ctx, tx, u, i, sprint)
				} else if (projectID != 0 || withoutBoard) && i.inBacklog != place.Backlog {
					if place.Backlog && i.status.Category != metadata.ToDo {
						return httpapi.Invalid(map[string]string{"issues": "Only To Do issues can move to the backlog."})
					}
					err = setBacklog(ctx, tx, u, i, place.Backlog)
				}
				if err != nil {
					return err
				}
			}
			if len(ids) == 0 {
				return errNotFound
			}
			if len(ids) == len(results) {
				results = nil
			}
			if anchor == nil {
				return nil
			}
			ids, err := families(ctx, tx, u, ids)
			if err != nil {
				return err
			}
			return insert(ctx, tx, u, at, in.RankAfterIssue != nil, ids)
		})
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "40001" && pg.Code != "40P01" {
			break
		}
	}
	if err != nil {
		return err
	}
	if results != nil {
		httpapi.JSON(w, http.StatusMultiStatus, map[string]any{"entries": results})
	} else {
		w.WriteHeader(http.StatusNoContent)
	}
	return nil
}

func setBacklog(ctx context.Context, tx pgx.Tx, u auth.User, i issue, backlog bool) error {
	tag, err := tx.Exec(ctx, `UPDATE issues SET in_backlog = $1, updated_at = clock_timestamp()
		WHERE id = $2 AND `+access.VisibleIssue("issues", "$3"), backlog, i.id, u.AccountID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errNotFound
	}
	from := i.location()
	i.inBacklog = backlog
	_, err = Record(ctx, tx, i.id, u, Change{Field: "location", FromText: from, ToText: i.location()})
	return err
}

// setSprint moves an issue to a sprint, or to the backlog without one.
func setSprint(ctx context.Context, tx pgx.Tx, u auth.User, i issue, to *Sprint) error {
	var target *int64
	if to != nil {
		target = &to.ID
	}
	if target == i.sprint || target != nil && i.sprint != nil && *target == *i.sprint {
		return nil
	}
	tag, err := tx.Exec(ctx, `UPDATE issues SET sprint_id = $1, in_backlog = $2, updated_at = clock_timestamp()
		WHERE id = $3 AND `+access.VisibleIssue("issues", "$4"), target, to == nil && i.status.Category == metadata.ToDo, i.id, u.AccountID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errNotFound
	}
	var from *Sprint
	if i.sprint != nil {
		from = &Sprint{ID: *i.sprint, Name: i.sprintName}
	}
	_, err = Record(ctx, tx, i.id, u, sprintChange(from, to))
	return err
}

type position struct{ id, rank int64 }

// Start with the immediate neighbours. In a crowded gap include nearby
// issues in the write, leaving room for more insertions at the same spot.
func insert(ctx context.Context, tx pgx.Tx, u auth.User, anchor issue, after bool, moving []int64) error {
	cut := anchor.rank
	if after {
		cut++
	}
	var last int64
	err := tx.QueryRow(ctx, `SELECT last_issue_number FROM projects WHERE id = $1 AND id IN (SELECT visible_projects($2))`, anchor.projectID, u.AccountID).Scan(&last)
	if err != nil {
		return err
	}
	for width := 1; ; width *= 2 {
		side := func(order string, edge int64) ([]position, int64, error) {
			rows, err := tx.Query(ctx, `SELECT id, rank FROM issues WHERE project_id = $1 AND project_id IN (SELECT visible_projects($2))
				AND NOT (id = ANY($3)) AND rank `+order+" LIMIT $5", anchor.projectID, u.AccountID, moving, cut, width)
			if err != nil {
				return nil, 0, err
			}
			found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (p position, err error) {
				err = row.Scan(&p.id, &p.rank)
				return p, err
			})
			if len(found) == width {
				edge = found[width-1].rank
				found = found[:width-1]
			}
			return found, edge, err
		}
		left, low, err := side("< $4 ORDER BY rank DESC", 0)
		if err != nil {
			return err
		}
		right, high, err := side(">= $4 ORDER BY rank", (last+1)*rankStep)
		if err != nil {
			return err
		}
		step := (high - low) / int64(len(left)+len(moving)+len(right)+1)
		if step == 0 || width > 1 && step < 1024 {
			continue
		}
		slices.Reverse(left)
		ids := []int64{}
		for _, p := range left {
			ids = append(ids, p.id)
		}
		ids = append(ids, moving...)
		for _, p := range right {
			ids = append(ids, p.id)
		}
		tag, err := tx.Exec(ctx, `UPDATE issues i SET rank = $1::bigint + m.n * $2::bigint
			FROM unnest($3::bigint[]) WITH ORDINALITY AS m(id,n)
			WHERE i.id = m.id AND i.project_id = $4 AND i.project_id IN (SELECT visible_projects($5))`, low, step, ids, anchor.projectID, u.AccountID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != int64(len(ids)) {
			return errNotFound
		}
		return nil
	}
}
