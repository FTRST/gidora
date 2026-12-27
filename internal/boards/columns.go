package boards

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/search"
)

const (
	maxColumns    = 50
	maxColumnName = 60
	maxLimit      = 1_000_000
)

// arrange returns the board's columns. Without a choice, each status is one.
func arrange(chosen []api.BoardColumn, statuses []metadata.Status) (columns []api.BoardColumn) {
	place := map[string]int{}
	for i, c := range chosen {
		for _, id := range c.Statuses {
			place[id] = i
		}
		c.Statuses = []string{}
		columns = append(columns, c)
	}
	for _, s := range statuses { // in the workflow's order
		id := strconv.Itoa(s.ID)
		if chosen == nil {
			columns = append(columns, api.BoardColumn{Name: s.Name, Statuses: []string{id}})
		} else if i, ok := place[id]; ok {
			columns[i].Statuses = append(columns[i].Statuses, id)
		}
	}
	return columns
}

var missingProject = httpapi.Fail(http.StatusNotFound, "The project was not found.")

func (s *Service) project(r *http.Request, u auth.User) (id int64, err error) {
	err = s.DB.QueryRow(r.Context(), `SELECT id FROM projects WHERE (id::text = $1 OR id = project_with_key($1))
		AND id IN (SELECT visible_projects($2))`, strings.ToUpper(r.PathValue("projectIdOrKey")), u.AccountID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, missingProject
	}
	return id, err
}

func (s *Service) getColumns(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ctx := r.Context()
	b, err := s.ofProject(r, u)
	if err != nil {
		return err
	}
	statuses, err := metadata.ProjectStatuses(ctx, s.DB, u.AccountID, b.ProjectID)
	if err != nil {
		return err
	}
	field, err := s.estimateField(ctx, u, b.ProjectID)
	if err != nil {
		return err
	}
	out := api.BoardColumns{Automatic: b.Columns == nil, Columns: arrange(b.Columns, statuses), Counts: map[string]int{}, Statuses: []api.StatusDetails{}}
	var ids []string
	err = s.filtered(ctx, u, b, func(db metadata.Querier, filter *search.Filter) error {
		counts, matches, err := boardCounts(ctx, db, b.ProjectID, u, filter)
		if err != nil {
			return err
		}
		estimates, err := columnEstimates(ctx, db, u, b.ProjectID, out.Columns, field, filter)
		if err == nil {
			out.Counts, ids, out.Estimates = counts, matches, estimates
		}
		return err
	})
	// Without its columns, nobody could repair the board.
	switch {
	case errors.Is(err, search.BadFilter):
		out.Filter = new(api.BoardColumnsFilterUnknown)
	case errors.Is(err, search.TimedOut):
		out.Filter = new(api.BoardColumnsFilterSlow)
	case err != nil:
		return err
	case b.Query != "":
		out.Filter = new(api.BoardColumnsFilterWorks)
	}
	if len(ids) > 0 {
		out.TransitionIssueIds = &ids
	}
	for _, status := range statuses {
		out.Statuses = append(out.Statuses, status.API(s.Auth.Origin(r)))
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

// onBoard continues the WHERE clause for the issues i that the boards of project $2
// show without a filter.
const onBoard = `
		AND CASE WHEN EXISTS (SELECT 1 FROM sprints WHERE project_id = $2)
			THEN i.sprint_id = (SELECT id FROM sprints WHERE project_id = $2 AND state = 'active')
			ELSE NOT i.in_backlog END`

// Count the whole board, including cards beyond the web app's display limit.
func boardCounts(ctx context.Context, db metadata.Querier, project int64, u auth.User, filter *search.Filter) (map[string]int, []string, error) {
	and, args, err := filter.After(3)
	if err != nil {
		return nil, nil, err
	}
	rows, err := db.Query(ctx, `SELECT i.status_id::text, count(*),
		array_agg(i.id::text) FILTER (WHERE NOT $3
			AND NOT EXISTS (SELECT 1 FROM project_permissions WHERE project_id = $2 AND account_id = $1 AND permission = $4)
			AND i.id IN (SELECT issue_id FROM issue_permissions WHERE project_id = $2 AND account_id = $1 AND permission = $4))
		FROM issues i
		WHERE i.project_id = $2 AND `+access.InProject("i")+` AND `+access.VisibleIssue("i", "$1")+onBoard+and+`
		GROUP BY i.status_id`, append([]any{u.AccountID, project, access.TransitionIssues.Allows(u.Administrator, nil), access.TransitionIssues}, args...)...)
	if err != nil {
		return nil, nil, err
	}
	counts := map[string]int{}
	var status string
	var count int
	var ids, matches []string
	_, err = pgx.ForEachRow(rows, []any{&status, &count, &matches}, func() error {
		counts[status] = count
		ids = append(ids, matches...)
		return nil
	})
	return counts, ids, err
}

func (s *Service) setColumns(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.Read[api.BoardColumnsChange](w, r)
	if err != nil {
		return err
	}
	b, err := s.ofProject(r, u)
	if err != nil {
		return err
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := access.Require(ctx, tx, u.AccountID, b.ProjectID, access.AdministerProjects); err != nil {
			return err
		}
		b, err := one(read(ctx, tx, u, "AND b.id = $2", b.ID)) // as it is now
		if err != nil {
			return err
		}
		statuses, err := metadata.ProjectStatuses(ctx, tx, u.AccountID, b.ProjectID)
		if err != nil {
			return err
		}
		if body.Seen != nil && !unchanged(*body.Seen, b.Columns, statuses) {
			return httpapi.Fail(http.StatusConflict, "Someone else changed the columns or the workflow meanwhile.")
		}
		chosen, err := check(body.Columns, statuses)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE boards SET columns = $2 WHERE id = $1 AND project_id IN (SELECT visible_projects($3))", b.ID, chosen, u.AccountID)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// unchanged says whether the columns are still as the person saw them.
func unchanged(seen api.BoardColumnsSeen, chosen []api.BoardColumn, statuses []metadata.Status) bool {
	return seen.Automatic == (chosen == nil) && slices.EqualFunc(seen.Columns, arrange(chosen, statuses), func(a, b api.BoardColumn) bool {
		return a.Name == b.Name && sameLimit(a.Min, b.Min) && sameLimit(a.Max, b.Max) && slices.Equal(a.Statuses, b.Statuses)
	})
}

func sameLimit(a, b *int) bool {
	return a == b || a != nil && b != nil && *a == *b
}

// check returns what to store, which is NULL for no columns.
func check(in []api.BoardColumn, statuses []metadata.Status) ([]byte, error) {
	if len(in) == 0 {
		return nil, nil
	}
	refuse := func(text string) ([]byte, error) {
		return nil, httpapi.Invalid(map[string]string{"columns": text})
	}
	if len(in) > maxColumns {
		return refuse("Use at most 50 columns.")
	}
	names, used := map[string]bool{}, map[string]bool{}
	for i, c := range in {
		name := strings.TrimSpace(c.Name)
		if name == "" || utf8.RuneCountInString(name) > maxColumnName || strings.ContainsRune(name, 0) {
			return refuse("Give each column a name of 1 to 60 characters.")
		}
		if names[strings.ToLower(name)] {
			return refuse("Give each column its own name.")
		}
		names[strings.ToLower(name)] = true
		if c.Min != nil && (*c.Min < 0 || *c.Min > maxLimit) {
			return refuse("Use a minimum from 0 to 1,000,000.")
		}
		if c.Max != nil && (*c.Max < 1 || *c.Max > maxLimit || c.Min != nil && *c.Min > *c.Max) {
			return refuse("Use a maximum from 1 to 1,000,000 at least as large as the minimum.")
		}
		for _, id := range c.Statuses {
			if used[id] || !slices.ContainsFunc(statuses, func(s metadata.Status) bool { return strconv.Itoa(s.ID) == id }) {
				return refuse("Use each status of the project's workflow in one column at most.")
			}
			used[id] = true
		}
		in[i].Name = name
		if c.Statuses == nil {
			in[i].Statuses = []string{}
		}
	}
	return json.Marshal(in)
}
