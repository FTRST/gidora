package issues

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

func (s *Service) WatchRoutes(mux *http.ServeMux) {
	const path = "/rest/api/3/issue/{issueIdOrKey}/watchers"
	mux.HandleFunc("GET "+path, s.Auth.Require(s.watchers))
	mux.HandleFunc("POST "+path, s.Auth.Require(s.changeWatcher))
	mux.HandleFunc("DELETE "+path, s.Auth.Require(s.changeWatcher))
	mux.HandleFunc("GET /rest/gidora/1/auto-watch", s.Auth.Require(s.getAutoWatch))
	mux.HandleFunc("PUT /rest/gidora/1/auto-watch", s.Auth.Require(s.setAutoWatch))
}

func (s *Service) getAutoWatch(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var enabled bool
	if err := s.DB.QueryRow(r.Context(), "SELECT auto_watch FROM users WHERE account_id = $1", u.AccountID).Scan(&enabled); err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, enabled)
	return nil
}

func (s *Service) setAutoWatch(w http.ResponseWriter, r *http.Request, u auth.User) error {
	enabled, err := httpapi.Read[*bool](w, r)
	if err != nil {
		return err
	}
	if enabled == nil {
		return httpapi.Fail(http.StatusBadRequest, "Send true or false.")
	}
	if _, err = s.DB.Exec(r.Context(), "UPDATE users SET auto_watch = $2 WHERE account_id = $1", u.AccountID, *enabled); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// AutoWatch runs in the transaction that caused the watch. An explicit stop wins.
// With a comment, not 0, only people who can see the comment start to watch.
// It only knows accounts, so the ID of a mentioned group starts no watches: the
// list of watchers would show who is in the group.
func AutoWatch(ctx context.Context, tx pgx.Tx, viewer auth.User, issueID, commentID int64, accounts ...string) error {
	_, err := tx.Exec(ctx, `INSERT INTO issue_watchers (issue_id, account_id, watching)
		SELECT i.id, u.account_id, true FROM issues i CROSS JOIN users u
		WHERE i.id = $1 AND i.project_id IN (SELECT visible_projects($2))
		  AND u.account_id = ANY($3) AND u.active AND u.auto_watch
		  AND `+access.VisibleIssue("i", "u.account_id")+`
		  AND ($4::bigint = 0 OR EXISTS (SELECT 1 FROM comments c WHERE c.id = $4 AND `+access.VisibleComment("c", "i", "u.account_id")+`))
		ON CONFLICT DO NOTHING`, issueID, viewer.AccountID, accounts, commentID)
	return err
}

func (i issue) watchSummary(origin string, viewer auth.User) api.Watchers {
	self := selfLink(origin, i.id) + "/watchers"
	count, watching := int32(len(i.watchers)), slices.Contains(i.watchers, viewer.AccountID)
	return api.Watchers{Self: &self, WatchCount: &count, IsWatching: &watching}
}

func (s *Service) watchers(w http.ResponseWriter, r *http.Request, u auth.User) error {
	i, err := find(r, s.DB, u)
	if err != nil {
		return err
	}
	users, err := s.Auth.Users(r.Context(), i.watchers)
	if err != nil {
		return err
	}
	origin := s.Auth.Origin(r)
	out := i.watchSummary(origin, u)
	people := make([]api.UserDetails, 0, len(i.watchers))
	for _, id := range i.watchers {
		p := users[id].API(origin, u)
		people = append(people, api.UserDetails{
			Self: p.Self, AccountId: p.AccountId, AccountType: (*string)(p.AccountType), DisplayName: p.DisplayName,
			EmailAddress: p.EmailAddress, Active: p.Active, TimeZone: p.TimeZone,
		})
	}
	slices.SortStableFunc(people, func(a, b api.UserDetails) int { return strings.Compare(*a.DisplayName, *b.DisplayName) })
	out.Watchers = &people
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) changeWatcher(w http.ResponseWriter, r *http.Request, u auth.User) error {
	i, err := find(r, s.DB, u)
	if err != nil {
		return err
	}
	add := r.Method == http.MethodPost
	var id string
	if add {
		id, err = httpapi.Read[api.AddWatcherJSONRequestBody](w, r)
		if err != nil {
			return err
		}
	} else if ids := r.URL.Query()["accountId"]; len(ids) == 1 {
		id = ids[0]
	}
	if !utf8.ValidString(id) || strings.TrimSpace(id) == "" || utf8.RuneCountInString(id) > 128 || strings.ContainsRune(id, 0) {
		return httpapi.Invalid(map[string]string{"accountId": "Send one account ID."})
	}
	err = pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		return watchOne(r, tx, u, i, id, add)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func watchOne(r *http.Request, tx pgx.Tx, u auth.User, i issue, id string, add bool) error {
	need := access.BrowseProjects
	if id != u.AccountID {
		need = access.ManageWatchers
	}

	if _, err := access.RequireOnIssue(r.Context(), tx, u.AccountID, i.projectID, i.id, need); err != nil {
		return err
	}
	result, err := tx.Exec(r.Context(), `INSERT INTO issue_watchers (issue_id, account_id, watching)
			SELECT i.id, u.account_id, $4::boolean FROM issues i CROSS JOIN users u
			WHERE i.id = $1 AND `+access.VisibleIssue("i", "$2")+`
			  AND u.account_id = $3 AND u.active AND `+access.VisibleIssue("i", "u.account_id")+`
			ON CONFLICT (issue_id, account_id) DO UPDATE SET watching = excluded.watching`, i.id, u.AccountID, id, add)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		if _, err := find(r, tx, u); err != nil {
			return err
		}
		return httpapi.Invalid(map[string]string{"accountId": "Choose someone who can see this issue."})
	}
	return nil
}

// autoWatch starts the watches of a new reporter or assignee, and of the people
// that the change mentioned.
func (i issue) autoWatch(ctx context.Context, tx pgx.Tx, u auth.User, before issue, mentioned []string) error {
	var accounts []string
	if i.reporter != before.reporter {
		accounts = append(accounts, i.reporter)
	}
	if i.assignee != nil && *i.assignee != deref(before.assignee) {
		accounts = append(accounts, *i.assignee)
	}
	accounts = append(accounts, mentioned...)
	if len(accounts) == 0 {
		return nil
	}
	return AutoWatch(ctx, tx, u, i.id, 0, accounts...)
}
