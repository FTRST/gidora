// Package search runs JQL against the issues a user can see.
package search

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/jql"
)

type service struct {
	*issues.Service
	secret [32]byte
}

func Routes(mux *http.ServeMux, list *issues.Service) {
	s := &service{Service: list}
	rand.Read(s.secret[:])
	mux.HandleFunc("GET /rest/api/3/search/jql", s.Auth.Require(s.search))
	mux.HandleFunc("POST /rest/api/3/search/jql", s.Auth.Require(s.search))
	mux.HandleFunc("POST /rest/api/3/search/approximate-count", s.Auth.Require(s.count))
	mux.HandleFunc("POST /rest/api/3/issue/archive", s.Auth.Require(s.archive))
	mux.HandleFunc("POST /rest/api/3/jql/parse", s.Auth.Require(s.parse))
	mux.HandleFunc("GET /rest/api/3/issue/picker", s.Auth.Require(s.picker))
	mux.HandleFunc("POST /rest/api/3/jql/match", s.Auth.Require(s.matches))
	mux.HandleFunc("POST /rest/api/3/jql/sanitize", s.Auth.Require(s.sanitize))
	mux.HandleFunc("POST /rest/api/3/jql/autocompletedata", s.Auth.Require(s.reference))
	mux.HandleFunc("GET /rest/api/3/jql/autocompletedata", s.Auth.Require(s.reference))
	mux.HandleFunc("GET /rest/api/3/jql/autocompletedata/suggestions", s.Auth.Require(s.suggestions))
}

func (s *service) token(viewer, query string, id int64, now time.Time) string {
	data := binary.BigEndian.AppendUint64(nil, uint64(id))
	data = binary.BigEndian.AppendUint64(data, uint64(now.UnixMicro()))
	mac := hmac.New(sha256.New, s.secret[:])
	mac.Write(data)
	mac.Write([]byte(viewer + "\x00" + query))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(data))
}

func (s *service) cursor(viewer, query, token string) (int64, time.Time, error) {
	if token == "" {
		return 0, time.Now().UTC().Truncate(time.Microsecond), nil
	}
	invalid := httpapi.Fail(400, "Invalid nextPageToken. Start the search again.")
	if len(token) != 64 {
		return 0, time.Time{}, invalid
	}
	data, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return 0, time.Time{}, invalid
	}
	id := int64(binary.BigEndian.Uint64(data))
	now := time.UnixMicro(int64(binary.BigEndian.Uint64(data[8:]))).UTC()
	if !hmac.Equal([]byte(token), []byte(s.token(viewer, query, id, now))) {
		return 0, time.Time{}, invalid
	}
	return id, now, nil
}

// TimedOut is the answer to a query that takes too long.
var TimedOut = httpapi.Fail(503, "Search timed out. Try a narrower query.")

func (s *service) read(ctx context.Context, fn func(pgx.Tx, []fields.Field) error) error {
	return read(ctx, s.DB, fn)
}

func read(ctx context.Context, db *pgxpool.Pool, fn func(pgx.Tx, []fields.Field) error) error {
	err := pgx.BeginTxFunc(ctx, db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL statement_timeout = '5s'"); err != nil {
			return err
		}
		all, err := fields.List(ctx, tx, nil)
		if err != nil {
			return err
		}
		return fn(tx, all)
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "57014" {
		return TimedOut
	}
	return err
}

// ownPlan has PostgreSQL plan a query for its values. A prepared statement soon
// gets one plan for all, which is wrong for either rare or frequent words. Don't
// use plan_cache_mode for this: it also applies inside of functions like watcher_ids,
// which would then be planned again for each issue.
const ownPlan = pgx.QueryExecModeDescribeExec

type planned struct{ pgx.Tx }

func (p planned) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return p.Tx.Query(ctx, sql, append([]any{ownPlan}, args...)...)
}

// compile returns the condition of a query, and that the issues belong in lists.
func compile(ctx context.Context, tx pgx.Tx, viewer string, now time.Time, q *jql.Query) (*builder, string, error) {
	b, filter, err := condition(ctx, tx, viewer, now, q)
	return b, " AND " + access.Listed("i") + filter, err
}

func condition(ctx context.Context, tx pgx.Tx, viewer string, now time.Time, q *jql.Query) (*builder, string, error) {
	refs, err := resolve(ctx, tx, viewer, q)
	if err != nil {
		return nil, "", err
	}
	b := &builder{viewer: viewer, refs: refs, now: now}
	filter, err := b.expression(q.Where, false)
	return b, " AND (" + filter + ")", err
}

func (s *service) count(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[*api.JQLCountRequestBean](w, r)
	if err != nil {
		return err
	}
	if in == nil {
		return httpapi.Fail(400, "Send a JSON object.")
	}

	var count int64
	ctx := r.Context()
	err = s.read(ctx, func(tx pgx.Tx, all []fields.Field) error {
		q, err := jql.NewCatalog(all, u.Administrator).Parse(value(in.Jql))
		if err != nil {
			return httpapi.Fail(400, err.Error())
		}
		b, filter, err := compile(ctx, tx, u.AccountID, time.Now().UTC(), q)
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx, "SELECT count(*) FROM issues i WHERE "+access.VisibleIssue("i", "$1")+filter, append([]any{ownPlan, u.AccountID}, b.args...)...).Scan(&count)
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, api.JQLCountResultsBean{Count: &count})
	return nil
}

func value(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

const maxPage = 200

func (s *service) search(w http.ResponseWriter, r *http.Request, u auth.User) error {
	params, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return httpapi.Fail(400, "Invalid query parameters.")
	}
	query, token, requested := params.Get("jql"), params.Get("nextPageToken"), params["fields"]
	limit := int32(50)
	if r.Method == http.MethodPost {
		in, err := httpapi.Read[*api.SearchAndReconcileRequestBean](w, r)
		if err != nil {
			return err
		}
		if in == nil {
			return httpapi.Fail(400, "Send a JSON object.")
		}
		if in.IncludeArchivedProjects != nil && *in.IncludeArchivedProjects {
			return httpapi.Fail(400, "Searches leave out archived projects. Bring a project back to search in it.")
		}
		query, token, requested = value(in.Jql), value(in.NextPageToken), nil
		if in.Fields != nil {
			requested = *in.Fields
		}
		if in.MaxResults != nil {
			limit = min(*in.MaxResults, maxPage)
		}
	} else {
		_, size, err := httpapi.Page(params, 50, maxPage)
		if err != nil {
			return err
		}
		limit = size
	}
	if limit < 1 {
		return httpapi.Fail(400, "maxResults must be positive.")
	}
	after, now, err := s.cursor(u.AccountID, query, token)
	if err != nil {
		return err
	}
	ctx := r.Context()
	var page issues.Page
	var definitions []fields.Field
	err = s.read(ctx, func(tx pgx.Tx, all []fields.Field) error {
		definitions = all
		q, err := jql.NewCatalog(all, u.Administrator).Parse(query)
		if err != nil {
			return httpapi.Fail(400, err.Error())
		}
		b, filter, err := compile(ctx, tx, u.AccountID, now, q)
		if err != nil {
			return err
		}
		rest := filter + b.page(q.OrderBy, after, int(limit))
		page, err = issues.List(ctx, planned{tx}, u, rest, b.args...)
		if err != nil || len(page) > 0 || after == 0 {
			return err
		}
		// Nothing after the last issue, or that issue is gone? An early end
		// would look like a complete result.
		last, err := issues.List(ctx, tx, u, "AND i.id = $2", after)
		if err == nil && len(last) == 0 {
			err = httpapi.Fail(400, "An issue was deleted, so the next page can't be found. Start the search again.")
		}
		return err
	})
	if err != nil {
		return err
	}
	last := len(page) <= int(limit)
	out := map[string]any{"isLast": last}
	if !last {
		page = page[:limit]
		out["nextPageToken"] = s.token(u.AccountID, query, page.ID(len(page)-1), now)
	}
	// Release the transaction before the shared issue writer loads people.
	out["issues"], err = s.WritePage(r, u, page, requested, definitions)
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, out)
	return nil
}
