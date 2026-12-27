package issues

import (
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

const historyColumns = "SELECT c.issue_id,c.id,c.author_account_id,c.created_at,shown.items,coalesce(c.rule_id,0)"

func (s *Service) changesByID(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[api.IssueChangelogIds](w, r)
	if err != nil {
		return err
	}
	if in.ChangelogIds == nil {
		return httpapi.Fail(400, "Send changelogIds.")
	}
	i, err := find(r, s.DB, u)
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), historyColumns+shownChanges+" AND c.id=ANY($3) ORDER BY c.id", u.AccountID, i.id, in.ChangelogIds)
	if err != nil {
		return err
	}
	entries, err := pgx.CollectRows(rows, pgx.RowToStructByPos[historyEntry])
	if err != nil {
		return err
	}
	values, err := s.historyValues(r, u, entries)
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, map[string]any{"histories": values, "total": len(values), "startAt": 0, "maxResults": len(values)})
	return nil
}

func (s *Service) bulkChanges(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[api.BulkChangelogRequestBean](w, r)
	if err != nil {
		return err
	}
	fields := valuesOf(in.FieldIds)
	size := 1000
	if in.MaxResults != nil {
		size = int(*in.MaxResults)
	}
	start := 0
	if in.NextPageToken != nil {
		start, err = strconv.Atoi(*in.NextPageToken)
	}
	if err != nil || start < 0 || size < 1 || size > 10000 || !validNames(in.IssueIdsOrKeys, 1000) || len(fields) > 0 && !validNames(fields, 10) {
		return httpapi.Fail(400, "Invalid changelog request.")
	}
	ids, keys, numbers := issueNames(in.IssueIdsOrKeys)
	rows, err := s.DB.Query(r.Context(), historyColumns+visibleChanges+" AND c.issue_id IN ("+namedIssues+`)
 AND (coalesce(cardinality($5::text[]),0)=0 OR EXISTS (
 SELECT FROM jsonb_array_elements(shown.items) item WHERE coalesce(item->>'fieldId',item->>'field')=ANY($5)))
 ORDER BY c.created_at,c.issue_id,c.id LIMIT $6 OFFSET $7`, u.AccountID, ids, keys, numbers, fields, size+1, start)
	if err != nil {
		return err
	}
	entries, err := pgx.CollectRows(rows, pgx.RowToStructByPos[historyEntry])
	if err != nil {
		return err
	}
	out := map[string]any{}
	if len(entries) > size {
		entries = entries[:size]
		out["nextPageToken"] = strconv.Itoa(start + size)
	}
	values, err := s.historyValues(r, u, entries)
	if err != nil {
		return err
	}
	type group struct {
		ID      string           `json:"issueId"`
		Changes []map[string]any `json:"changeHistories"`
	}
	groups := []*group{}
	seen := map[int64]*group{}
	for n, e := range entries {
		g := seen[e.Issue]
		if g == nil {
			g = &group{ID: strconv.FormatInt(e.Issue, 10)}
			seen[e.Issue] = g
			groups = append(groups, g)
		}
		g.Changes = append(g.Changes, values[n])
	}
	out["issueChangeLogs"] = groups
	httpapi.JSON(w, 200, out)
	return nil
}
