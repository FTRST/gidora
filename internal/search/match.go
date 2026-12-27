package search

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/jql"
)

// Check returns what is wrong with a query of viewer, or nothing. An order at
// its end has no effect here.
func Check(ctx context.Context, tx pgx.Tx, viewer auth.User, query string) (problem string, err error) {
	_, _, problem, err = prepare(ctx, tx, viewer, query)
	return problem, err
}

// Match says whether the query fits this issue for viewer, or what is wrong with
// the query. An archived issue can fit too: a webhook tells that it was archived.
func Match(ctx context.Context, tx pgx.Tx, viewer auth.User, query string, issueID int64) (found bool, problem string, err error) {
	filter, plan, problem, err := prepare(ctx, tx, viewer, query)
	if err != nil || problem != "" {
		return false, problem, err
	}
	// The filter numbers its arguments from $2, so the issue comes last.
	b := plan.builder
	id := b.bind(issueID)
	err = tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM issues i WHERE "+access.VisibleIssue("i", "$1")+filter+" AND i.id = "+id+")",
		append([]any{viewer.AccountID}, b.args...)...).Scan(&found)
	return found, "", err
}

type matchPlan struct {
	*builder
	order []jql.Sort
}

func prepare(ctx context.Context, tx pgx.Tx, viewer auth.User, query string) (filter string, plan *matchPlan, problem string, err error) {
	all, err := fields.List(ctx, tx, nil)
	if err != nil {
		return "", nil, "", err
	}
	q, err := jql.NewCatalog(all, viewer.Administrator).Parse(query)
	if err != nil {
		return "", nil, err.Error(), nil
	}
	b, filter, err := condition(ctx, tx, viewer.AccountID, time.Now().UTC(), q)
	var known *httpapi.Error
	if errors.As(err, &known) {
		return "", nil, known.Message, nil
	}
	if err != nil {
		return "", nil, "", err
	}
	return filter, &matchPlan{b, q.OrderBy}, "", nil
}

// ProjectMatch is one visible issue in a scheduled selection.
type ProjectMatch struct {
	ID    int64
	Key   string
	Total int64
}

// ProjectMatches returns up to limit matches in query order. Only a trial
// needs the exact count. A real run can stop at the first excess match.
func ProjectMatches(ctx context.Context, tx pgx.Tx, viewer auth.User, project int64, query string, limit int, count bool) ([]ProjectMatch, string, error) {
	filter, plan, problem, err := prepare(ctx, tx, viewer, query)
	if err != nil || problem != "" {
		return nil, problem, err
	}
	if len(plan.order) == 0 {
		plan.order = []jql.Sort{{Field: "updated"}, {Field: "key"}}
	}
	total := "0"
	if count {
		total = "count(*) OVER ()"
	}
	rest := " AND " + access.Listed("i") + filter + " AND i.project_id = " + plan.bind(project) + plan.page(plan.order, 0, limit-1)
	rows, err := tx.Query(ctx, "SELECT i.id, p.key || '-' || i.number, "+total+" FROM issues i JOIN projects p ON p.id = i.project_id WHERE "+access.VisibleIssue("i", "$1")+rest, append([]any{ownPlan, viewer.AccountID}, plan.args...)...)
	if err != nil {
		return nil, "", err
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ProjectMatch])
	return found, "", err
}
