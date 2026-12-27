package issues

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

func (s *Service) createIssues(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.Read[struct {
		Updates []json.RawMessage `json:"issueUpdates"`
	}](w, r)
	if err != nil {
		return err
	}
	if len(body.Updates) < 1 || len(body.Updates) > 50 {
		return badBulk
	}
	created := []api.CreatedIssue{}
	failures := []api.BulkOperationErrorResult{}
	for n, raw := range body.Updates {
		var in input
		var result api.CreatedIssue
		if json.Unmarshal(raw, &in) != nil {
			err = badBulk
		} else {
			result, err = s.createOne(r, u, in)
		}
		if err == nil {
			created = append(created, result)
			continue
		}
		var known *httpapi.Error
		var pg *pgconn.PgError
		if errors.As(err, &pg) && (pg.Code == "22021" || pg.Code == "22P05") {
			known = httpapi.Fail(400, "The request contains characters that can't be stored.")
		} else if !errors.As(err, &known) {
			return err
		}
		messages := []string{}
		if known.Message != "" {
			messages = append(messages, known.Message)
		}
		detail := api.ErrorCollection{ErrorMessages: &messages}
		if known.Fields != nil {
			detail.Errors = &known.Fields
		}
		failures = append(failures, api.BulkOperationErrorResult{FailedElementNumber: new(int32(n)), Status: new(int32(known.Status)), ElementErrors: &detail})
	}
	httpapi.JSON(w, 201, api.CreatedIssues{Issues: &created, Errors: &failures})
	return nil
}

func (s *Service) bulkFetch(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.Read[api.BulkFetchIssueRequestBean](w, r)
	if err != nil {
		return err
	}
	if !validNames(body.IssueIdsOrKeys, 100) {
		return badBulk
	}
	ids, err := s.bulkIDs(r, u, body.IssueIdsOrKeys)
	if err != nil {
		return err
	}
	page, err := List(r.Context(), s.DB, u, "AND i.id=ANY($2) ORDER BY i.id", ids)
	if err != nil {
		return err
	}
	found := map[int64]bool{}
	for _, i := range page {
		found[i.id] = true
	}
	failures := []api.IssueError{}
	for _, id := range ids {
		if !found[id] {
			failures = append(failures, api.IssueError{ErrorMessage: new("Issue not found.")})
		}
	}
	results, err := s.write(r, u, page, readFieldFilter(url.Values{"fields": valuesOf(body.Fields)}))
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, map[string]any{"issues": results, "issueErrors": failures})
	return nil
}

func (s *Service) bulkWatching(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.Read[api.IssueList](w, r)
	if err != nil {
		return err
	}
	if !validNames(body.IssueIds, 1000) {
		return badBulk
	}
	ids, err := s.bulkIDs(r, u, body.IssueIds)
	if err != nil {
		return err
	}
	page, err := List(r.Context(), s.DB, u, "AND i.id=ANY($2)", ids)
	if err != nil {
		return err
	}
	watching := map[string]bool{}
	for _, i := range page {
		watching[strconv.FormatInt(i.id, 10)] = slices.Contains(i.watchers, u.AccountID)
	}
	httpapi.JSON(w, 200, api.BulkIssueIsWatching{IssuesIsWatching: &watching})
	return nil
}
