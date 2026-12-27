package search

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/jql"
	"github.com/occupysaas/gidora/internal/metadata"
)

// BadFilter is the answer if a saved filter can't run for this person. It doesn't
// say why: the filter can name something that they may not know about.
var BadFilter = httpapi.Invalid(map[string]string{"filter": "The filter of this board names something that was deleted or that you can't see. An administrator of the project can change it."})

// Filter limits another list of issues to those that a query finds.
type Filter struct {
	viewer string
	refs   references
	where  *jql.Expr
	now    time.Time
	// The page of one project shows an archived project too.
	inProject bool
}

func (f *Filter) listed(alias string) string {
	if f.inProject {
		return access.InProject(alias)
	}
	return access.Listed(alias)
}

// After returns a condition that continues the WHERE clause for the issues i, and
// its arguments. In that query $1 is the viewer, and others says how many more
// arguments it has. A nil filter adds nothing.
func (f *Filter) After(others int) (string, []any, error) {
	if f == nil {
		return "", nil, nil
	}
	b := &builder{viewer: f.viewer, refs: f.refs, now: f.now, args: make([]any, others)}
	where, err := b.expression(f.where, false)
	return " AND " + f.listed("i") + " AND (" + where + ")", b.args[others:], err
}

// Filtered runs fn with the intersection of saved filters, for this viewer and the board of a project. It returns BadFilter or
// TimedOut if that isn't possible. The querier gives each query a plan of its
// own, and reads everything as of one moment. Don't use another connection in fn.
func Filtered(ctx context.Context, db *pgxpool.Pool, u auth.User, queries []string, fn func(metadata.Querier, *Filter) error) error {
	// Whoever saved it couldn't use what only server administrators can.
	u.Administrator = false
	return filtered(ctx, db, u, queries, true, fn)
}

// FilteredAs is Filtered for a query that isn't meant for everyone, and not for one
// project. It can use all that u can use in a search.
func FilteredAs(ctx context.Context, db *pgxpool.Pool, u auth.User, query string, fn func(metadata.Querier, *Filter) error) error {
	return filtered(ctx, db, u, []string{query}, false, fn)
}

func filtered(ctx context.Context, db *pgxpool.Pool, u auth.User, queries []string, inProject bool, fn func(metadata.Querier, *Filter) error) error {
	return read(ctx, db, func(tx pgx.Tx, all []fields.Field) error {
		catalog := jql.NewCatalog(all, u.Administrator)
		q := &jql.Query{}
		for _, query := range queries {
			part, err := catalog.Parse(query)
			if err != nil {
				return BadFilter
			}
			q.Custom = part.Custom
			if q.Where == nil {
				q.Where = part.Where
			} else if part.Where != nil {
				q.Where = &jql.Expr{Op: jql.And, Left: q.Where, Right: part.Where}
			}
		}
		var err error
		f := &Filter{viewer: u.AccountID, where: q.Where, now: time.Now().UTC(), inProject: inProject}
		if f.refs, err = resolve(ctx, tx, u.AccountID, q); err == nil {
			_, _, err = f.After(0)
		}
		var known *httpapi.Error
		if errors.As(err, &known) {
			return BadFilter
		}
		if err != nil {
			return err
		}
		return fn(planned{tx}, f)
	})
}

// CheckFilter returns what is wrong with a query that is to be saved as a filter
// for other people, or nothing.
func CheckFilter(ctx context.Context, tx pgx.Tx, viewer, query string) (problem string, err error) {
	all, err := fields.List(ctx, tx, nil)
	if err != nil {
		return "", err
	}
	q, err := jql.NewCatalog(all, true).Parse(query)
	if err != nil {
		return err.Error(), nil
	}
	if _, err := jql.NewCatalog(all, false).Parse(query); err != nil {
		return "Leave out membersOf(). It works only for server administrators, and the board is for everyone.", nil
	}
	if len(q.OrderBy) > 0 {
		return "Leave out ORDER BY. The cards on a board have an order of their own.", nil
	}
	_, _, problem, err = prepare(ctx, tx, auth.User{AccountID: viewer}, query)
	return problem, err
}
