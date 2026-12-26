package issues

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

const rankStep int64 = 1_000_000_000

type rankResult struct {
	Issue  string `json:"issue"`
	Status int    `json:"status"`
}

func (s *Service) rank(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.Read[json.RawMessage](w, r)
	if err != nil {
		return err
	}
	var in api.RankIssuesJSONBody
	var fields map[string]json.RawMessage
	if r.URL.RawQuery != "" || json.Unmarshal(body, &fields) != nil || len(fields) != 2 || fields["issues"] == nil ||
		fields["rankBeforeIssue"] == nil && fields["rankAfterIssue"] == nil || json.Unmarshal(body, &in) != nil ||
		in.Issues == nil || len(*in.Issues) < 1 || len(*in.Issues) > 50 || (in.RankBeforeIssue == nil) == (in.RankAfterIssue == nil) {
		return httpapi.Fail(http.StatusBadRequest, "Send 1 to 50 issues and either rankBeforeIssue or rankAfterIssue.")
	}
	anchor := in.RankBeforeIssue
	if anchor == nil {
		anchor = in.RankAfterIssue
	}
	if *anchor == "" || slices.Contains(*in.Issues, "") {
		return httpapi.Fail(http.StatusBadRequest, "Use nonempty issue IDs or keys.")
	}
	ctx := r.Context()
	var results []rankResult
	// Retry the entire read and write on a serialization failure or deadlock.
	for {
		err = pgx.BeginTxFunc(ctx, s.DB, pgx.TxOptions{IsoLevel: pgx.Serializable}, func(tx pgx.Tx) error {
			at, err := findNamed(ctx, tx, u, *anchor, false)
			if err != nil {
				return err
			}
			if _, err := access.Require(ctx, tx, u.AccountID, at.projectID, access.Member); err != nil {
				return err
			}
			ids := []int64{}
			results = nil
			for _, key := range *in.Issues {
				i, err := findNamed(ctx, tx, u, key, false)
				if errors.Is(err, errNotFound) {
					results = append(results, rankResult{key, http.StatusNotFound})
					continue
				}
				if err != nil {
					return err
				}
				if i.projectID != at.projectID || i.id == at.id || slices.Contains(ids, i.id) {
					return httpapi.Fail(http.StatusBadRequest, "Choose distinct issues in the same project.")
				}
				ids = append(ids, i.id)
				results = append(results, rankResult{key, http.StatusNoContent})
			}
			if len(ids) == 0 {
				return errNotFound
			}
			if len(ids) == len(results) {
				results = nil
			}
			return place(ctx, tx, u, at, in.RankAfterIssue != nil, ids)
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

type position struct{ id, rank int64 }

// Start with the immediate neighbours. In a crowded gap include nearby
// issues in the write, leaving room for more insertions at the same spot.
func place(ctx context.Context, tx pgx.Tx, u auth.User, anchor issue, after bool, moving []int64) error {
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
