package search

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/jql"
)

// Each issue is a step of its own that waits for its turn among the jobs of others.
const mostArchived = 10000

// archive queues the issues that a query finds now, and answers with where to
// follow the job.
func (s *service) archive(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[api.ArchiveIssueAsyncRequest](w, r)
	if err != nil {
		return err
	}
	if value(in.Jql) == "" {
		return httpapi.Fail(400, "Send a query. An empty one would archive everything.")
	}
	ctx := r.Context()
	var ids []int64
	err = s.read(ctx, func(tx pgx.Tx, all []fields.Field) error {
		q, err := jql.NewCatalog(all, u.Administrator).Parse(*in.Jql)
		if err != nil {
			return httpapi.Fail(400, err.Error())
		}
		b, filter, err := compile(ctx, tx, u.AccountID, time.Now().UTC(), q)
		if err != nil {
			return err
		}
		// Sub-tasks are last. Most of them are gone with their parents by then.
		rows, err := tx.Query(ctx, "SELECT i.id FROM issues i WHERE "+access.VisibleIssue("i", "$1")+filter+
			" ORDER BY "+issues.Follows("i")+", i.id LIMIT "+b.bind(mostArchived+1), append([]any{ownPlan, u.AccountID}, b.args...)...)
		if err != nil {
			return err
		}
		ids, err = pgx.CollectRows(rows, pgx.RowTo[int64])
		return err
	})
	switch {
	case err != nil:
		return err
	case len(ids) == 0:
		return httpapi.Fail(400, "The query finds no issues.")
	case len(ids) > mostArchived:
		return httpapi.Fail(400, "The query finds more than 10000 issues. Archive them in parts.")
	}
	task, err := s.Archive(ctx, u, ids)
	if err != nil {
		return err
	}
	if task == "" {
		return httpapi.Fail(http.StatusPreconditionFailed, "A job is already running.")
	}
	httpapi.JSON(w, http.StatusAccepted, s.Auth.Origin(r)+"/rest/api/3/task/"+task)
	return nil
}
