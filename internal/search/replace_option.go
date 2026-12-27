package search

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
)

func ReplaceOption(mux *http.ServeMux, accounts *auth.Service) {
	mux.HandleFunc("DELETE /rest/api/3/field/{fieldId}/context/{contextId}/option/{optionId}/issue", accounts.Require(func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		if !u.Administrator {
			return access.Forbidden
		}
		ctx := r.Context()
		key, old, next := r.PathValue("fieldId"), r.PathValue("optionId"), r.URL.Query().Get("replaceWith")
		query := strings.TrimSpace(r.URL.Query().Get("jql"))
		if strings.ContainsRune(query, 0) || r.URL.Query().Has("jql") && query == "" {
			return httpapi.Fail(400, "Supply a nonempty query or omit jql.")
		}
		if strings.ContainsRune(key, 0) || next == old || r.URL.Query().Has("replaceWith") && next == "" {
			return httpapi.Fail(400, "Choose another option.")
		}
		for _, s := range []string{old, r.PathValue("contextId"), next} {
			if s != "" {
				if n, err := strconv.ParseInt(s, 10, 64); err != nil || n < 1 {
					return httpapi.Fail(400, "Use numeric choice and context IDs.")
				}
			}
		}
		var ids []int64
		err := pgx.BeginFunc(ctx, accounts.DB, func(tx pgx.Tx) error {
			if err := audit.Record(ctx, tx, u.AccountID, "api"); err != nil {
				return err
			}
			var fieldID int64
			var contextID int64
			err := tx.QueryRow(ctx, `SELECT f.id,c.id FROM custom_fields f JOIN field_contexts c ON c.field_id=f.id
    JOIN custom_options o ON o.context_id=c.id WHERE NOT f.trashed AND 'customfield_'||f.id=$1 AND c.id::text=$2 AND o.id::text=$3`, key, r.PathValue("contextId"), old).Scan(&fieldID, &contextID)
			if err != nil {
				return err
			}
			filter, plan, problem, err := prepare(ctx, tx, u, query)
			if err != nil {
				return err
			}
			if problem != "" {
				return httpapi.Fail(400, problem)
			}
			// Bind after the query's arguments. Check the same selection again
			// under the project and screen locks before changing any issue.
			selection := ` FROM issues i JOIN custom_values v ON v.issue_id=i.id
                WHERE ` + access.VisibleIssue("i", "$1") + " AND " + access.Listed("i") + " AND " + fields.Exists("v.field_id", "i") + filter +
				" AND v.field_id=" + plan.bind(fieldID) + " AND v.option_id=" + plan.bind(old) + "::text::bigint" +
				" AND EXISTS(SELECT FROM field_context(v.field_id,i.project_id,i.type_id) c WHERE c=" + plan.bind(contextID) + ")"
			args := append([]any{ownPlan, u.AccountID}, plan.args...)
			rows, err := tx.Query(ctx, `SELECT id FROM projects WHERE id IN (SELECT visible_projects($1)) AND id IN (SELECT i.project_id`+selection+` ORDER BY i.id LIMIT 101) ORDER BY id FOR UPDATE`, args...)
			if err != nil {
				return err
			}
			projects, err := pgx.CollectRows(rows, pgx.RowTo[int64])
			if err != nil {
				return err
			}
			for _, id := range projects {
				if _, err = access.Require(ctx, tx, u.AccountID, id, access.AdministerProjects); err != nil {
					return err
				}
			}
			if _, err = fields.LockScreens(ctx, tx); err != nil {
				return err
			}
			rows, err = tx.Query(ctx, "SELECT i.id,i.project_id"+selection+" ORDER BY i.id LIMIT 101", args...)
			if err != nil {
				return err
			}
			list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct{ ID, Project int64 }])
			if err != nil {
				return err
			}
			if len(list) > 100 {
				return httpapi.Fail(400, "Replace a choice on at most 100 issues at once.")
			}
			ids = []int64{}
			for _, i := range list {
				if !slices.Contains(projects, i.Project) {
					return httpapi.Fail(409, "The issues changed. Try again.")
				}
				ids = append(ids, i.ID)
			}
			locked, err := tx.Exec(ctx, "SELECT FROM issues i WHERE i.id=ANY($2) AND i.project_id=ANY($3) AND "+
				access.VisibleIssue("i", "$1")+" AND "+access.Listed("i")+" ORDER BY i.id FOR UPDATE", u.AccountID, ids, projects)
			if err != nil {
				return err
			}
			if locked.RowsAffected() != int64(len(ids)) {
				return httpapi.Fail(409, "The issues changed. Try again.")
			}
			return issues.ReplaceChoice(ctx, tx, u, ids, key, contextID, old, next)
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return httpapi.Fail(404, "Choice not found.")
		}
		if err != nil {
			return err
		}
		now := time.Now().UnixMilli()
		httpapi.JSON(w, 303, api.TaskProgressBeanRemoveOptionFromIssuesResult{Id: old, Self: accounts.Origin(r) + r.URL.Path, Status: "COMPLETE", Progress: 100, Submitted: now, LastUpdate: now, Finished: &now, Result: &api.RemoveOptionFromIssuesResult{ModifiedIssues: &ids, UnmodifiedIssues: &[]int64{}}})
		return nil
	}))
}
