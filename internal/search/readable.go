package search

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/jql"
)

// Readable says for each query whether this person could run it, so that everything
// it names is something they can see. Only show them a query of someone else if so.
func Readable(ctx context.Context, tx pgx.Tx, viewer auth.User, queries []string) ([]bool, error) {
	out := make([]bool, len(queries))
	if len(queries) == 0 {
		return out, nil
	}
	all, err := fields.List(ctx, tx, nil)
	if err != nil {
		return nil, err
	}
	catalog := jql.NewCatalog(all, viewer.Administrator)
	parsed, together := parseTogether(catalog, queries)
	refs, err := resolve(ctx, tx, viewer.AccountID, together)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	for i, q := range parsed {
		if q == nil {
			continue
		}
		b := &builder{viewer: viewer.AccountID, refs: refs, now: now}
		_, err := b.expression(q.Where, false)
		var known *httpapi.Error
		if err != nil && !errors.As(err, &known) {
			return nil, err
		}
		out[i] = err == nil
	}
	return out, nil
}

// Resolve names across a batch once. A nil entry marks a syntax error.
func parseTogether(catalog jql.Catalog, queries []string) ([]*jql.Query, *jql.Query) {
	parsed := make([]*jql.Query, len(queries))
	together := &jql.Query{}
	for i, query := range queries {
		q, err := catalog.Parse(query)
		if err != nil {
			continue
		}
		parsed[i], together.Custom = q, q.Custom
		if q.Where != nil {
			together.Where = &jql.Expr{Op: jql.Or, Left: together.Where, Right: q.Where}
		}
	}
	return parsed, together
}
