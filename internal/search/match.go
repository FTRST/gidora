package search

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/jql"
)

// Check returns what is wrong with a query of a server administrator, or
// nothing. An order at its end has no effect here.
func Check(ctx context.Context, tx pgx.Tx, viewer, query string) (problem string, err error) {
	_, _, problem, err = prepare(ctx, tx, viewer, query)
	return problem, err
}

// Match says whether a server administrator finds this issue with the query, or
// what is wrong with the query.
func Match(ctx context.Context, tx pgx.Tx, viewer, query string, issueID int64) (found bool, problem string, err error) {
	filter, args, problem, err := prepare(ctx, tx, viewer, query)
	if err != nil || problem != "" {
		return false, problem, err
	}
	// The filter numbers its arguments from $2, so the issue comes last.
	b := builder{args: args}
	id := b.bind(issueID)
	err = tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM issues i WHERE "+access.VisibleIssue("i", "$1")+filter+" AND i.id = "+id+")",
		append([]any{viewer}, b.args...)...).Scan(&found)
	return found, "", err
}

func prepare(ctx context.Context, tx pgx.Tx, viewer, query string) (filter string, args []any, problem string, err error) {
	all, err := fields.List(ctx, tx, nil)
	if err != nil {
		return "", nil, "", err
	}
	q, err := jql.NewCatalog(all, true).Parse(query)
	if err != nil {
		return "", nil, err.Error(), nil
	}
	b, filter, err := compile(ctx, tx, viewer, time.Now().UTC(), q)
	var known *httpapi.Error
	if errors.As(err, &known) {
		return "", nil, known.Message, nil
	}
	if err != nil {
		return "", nil, "", err
	}
	return filter, b.args, "", nil
}
