package boards

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
)

// closedSprints lists the closed sprints of a project, newest first.
func (s *Service) closedSprints(w http.ResponseWriter, r *http.Request, u auth.User) error {
	project, err := s.project(r, u)
	if err != nil {
		return err
	}
	start, size, err := httpapi.Page(r.URL.Query(), 20, 100)
	if err != nil {
		return err
	}
	ctx := r.Context()
	out := api.ClosedSprints{StartAt: start, MaxResults: size, Values: []api.ClosedSprint{}}
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM sprints
		WHERE project_id = $1 AND state = 'closed' AND project_id IN (SELECT visible_projects($2))`, project, u.AccountID).Scan(&out.Total); err != nil {
		return err
	}
	found, err := issues.ReadSprints(ctx, s.DB, u, `AND s.project_id = $2 AND s.state = 'closed'
		ORDER BY s.completed_at DESC NULLS LAST, s.id DESC LIMIT $3 OFFSET $4`, project, size, start)
	if err != nil {
		return err
	}
	ids := make([]int64, len(found))
	for i, sprint := range found {
		ids[i] = sprint.ID
	}
	counts, err := s.closedCounts(ctx, u, ids...)
	if err != nil {
		return err
	}
	for _, sprint := range found {
		out.Values = append(out.Values, api.ClosedSprint{Sprint: sprint.API(s.Auth.Origin(r)), Counts: counts[sprint.ID]})
	}
	out.IsLast = start+int64(len(found)) >= out.Total
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

// closedCounts says how many issues each sprint had finished when it closed. It
// counts only those that u can see, and has no entry for a sprint without any.
func (s *Service) closedCounts(ctx context.Context, u auth.User, sprints ...int64) (map[int64]api.SprintCounts, error) {
	rows, err := s.DB.Query(ctx, `SELECT m.sprint_id, count(*) FILTER (WHERE m.finished), count(*) FILTER (WHERE NOT m.finished)
		FROM sprint_issues m JOIN issues i ON i.id = m.issue_id
		WHERE m.sprint_id = ANY($1) AND NOT `+issues.Follows("i")+` AND `+access.VisibleIssue("i", "$2")+` GROUP BY m.sprint_id`, sprints, u.AccountID)
	if err != nil {
		return nil, err
	}
	out := map[int64]api.SprintCounts{}
	var id int64
	var counts api.SprintCounts
	_, err = pgx.ForEachRow(rows, []any{&id, &counts.Finished, &counts.Unfinished}, func() error {
		out[id] = counts
		return nil
	})
	return out, err
}

func (s *Service) backlogSettings(w http.ResponseWriter, r *http.Request, u auth.User) error {
	project, err := s.project(r, u)
	if err != nil {
		return err
	}
	var out api.BacklogSettings
	err = s.DB.QueryRow(r.Context(), "SELECT backlog_without_finished FROM projects WHERE id = $1 AND id IN (SELECT visible_projects($2))",
		project, u.AccountID).Scan(&out.WithoutFinished)
	if errors.Is(err, pgx.ErrNoRows) {
		return missingProject
	}
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) setBacklogSettings(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.Read[struct {
		WithoutFinished *bool `json:"withoutFinished"`
	}](w, r)
	if err != nil {
		return err
	}
	if body.WithoutFinished == nil {
		return httpapi.Invalid(map[string]string{"withoutFinished": "Send true or false."})
	}
	project, err := s.project(r, u)
	if err != nil {
		return err
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := access.Require(ctx, tx, u.AccountID, project, access.ManageSprints); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "UPDATE projects SET backlog_without_finished = $2 WHERE id = $1", project, *body.WithoutFinished)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
