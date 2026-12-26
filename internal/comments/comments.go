// Package comments stores the comments on issues and answers their operations.
package comments

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/notifications"
)

// Service answers the comment operations.
type Service struct {
	DB   *pgxpool.Pool
	Auth *auth.Service
}

// Routes adds the comment operations.
func (s *Service) Routes(mux *http.ServeMux) {
	const all = "/rest/api/3/issue/{issueIdOrKey}/comment"
	mux.HandleFunc("GET "+all, s.Auth.Require(s.page))
	mux.HandleFunc("POST "+all, s.Auth.Require(s.add))
	mux.HandleFunc("PUT "+all+"/{id}", s.Auth.Require(s.edit))
	mux.HandleFunc("DELETE "+all+"/{id}", s.Auth.Require(s.remove))
	// With "comment" in the pattern, ServeMux couldn't choose between this and
	// issue/createmeta/{projectIdOrKey}/issuetypes, and refuses to start.
	get := s.Auth.Require(s.get)
	mux.HandleFunc("GET /rest/api/3/issue/{issueIdOrKey}/{part}/{id}", httpapi.Handle(func(w http.ResponseWriter, r *http.Request) error {
		if r.PathValue("part") != "comment" {
			return httpapi.Fail(http.StatusNotFound, "There is nothing at this address.")
		}
		get(w, r)
		return nil
	}))
}

type comment struct {
	id, issueID int64
	author      string
	body        json.RawMessage
	created     time.Time
	edited      *time.Time // nil if it never was
}

// querier is a database pool or a transaction.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// from starts every query for comments. $1 is the viewer and $2 the issue.
var from = ` FROM comments c JOIN issues i ON i.id = c.issue_id
	WHERE ` + access.VisibleIssue("i", "$1") + ` AND c.issue_id = $2`

// list returns comments that viewer can see. rest continues the WHERE clause,
// and its own arguments start at $3.
func list(ctx context.Context, db querier, viewer auth.User, issueID int64, rest string, args ...any) ([]comment, error) {
	rows, err := db.Query(ctx, "SELECT c.id, c.issue_id, c.author_account_id, c.body, c.created_at, c.edited_at"+from+rest,
		append([]any{viewer.AccountID, issueID}, args...)...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (c comment, err error) {
		err = row.Scan(&c.id, &c.issueID, &c.author, &c.body, &c.created, &c.edited)
		return c, err
	})
}

// find returns the comment of this issue that r names.
func find(r *http.Request, db querier, viewer auth.User, issueID int64) (comment, error) {
	notFound := httpapi.Fail(http.StatusNotFound, "The comment was not found.")
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return comment{}, notFound
	}
	found, err := list(r.Context(), db, viewer, issueID, " AND c.id = $3", id)
	if err != nil {
		return comment{}, err
	}
	if len(found) == 0 {
		return comment{}, notFound
	}
	return found[0], nil
}

// write returns comments in the API's format.
func (s *Service) write(r *http.Request, viewer auth.User, found ...comment) ([]map[string]any, error) {
	ids := make([]string, len(found))
	for n, c := range found {
		ids[n] = c.author
	}
	people, err := s.Auth.Users(r.Context(), ids)
	if err != nil {
		return nil, err
	}
	origin := s.Auth.Origin(r)
	out := make([]map[string]any, len(found))
	for n, c := range found {
		// Only the author can edit a comment, so they are its last editor too.
		author, updated := people[c.author].API(origin, viewer), c.created
		if c.edited != nil {
			updated = *c.edited
		}
		out[n] = map[string]any{
			"self": fmt.Sprintf("%s/rest/api/3/issue/%d/comment/%d", origin, c.issueID, c.id), "id": strconv.FormatInt(c.id, 10),
			"author": author, "updateAuthor": author, "body": c.body,
			"created": c.created.UTC().Format(issues.TimeFormat), "updated": updated.UTC().Format(issues.TimeFormat),
		}
	}
	return out, nil
}

func (s *Service) reply(w http.ResponseWriter, r *http.Request, u auth.User, status int, c comment) error {
	out, err := s.write(r, u, c)
	if err != nil {
		return err
	}
	httpapi.JSON(w, status, out[0])
	return nil
}

// By ID is by creation too: comments are numbered while their issue is locked.
var orders = map[string]string{"": "c.id", "created": "c.id", "-created": "c.id DESC"}

func (s *Service) page(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := r.URL.Query()
	startAt, maxResults, err := httpapi.Page(q, 100, 100)
	if err != nil {
		return err
	}
	// An unescaped + in an address arrives as a space.
	order, ok := orders[strings.TrimLeft(q.Get("orderBy"), "+ ")]
	if !ok {
		return httpapi.Fail(http.StatusBadRequest, "orderBy can be created, +created or -created.")
	}
	issue, err := issues.Find(r, s.DB, u)
	if err != nil {
		return err
	}
	var total int64
	if err := s.DB.QueryRow(r.Context(), "SELECT count(*)"+from, u.AccountID, issue.ID).Scan(&total); err != nil {
		return err
	}
	found, err := list(r.Context(), s.DB, u, issue.ID, " ORDER BY "+order+" LIMIT $3 OFFSET $4", maxResults, startAt)
	if err != nil {
		return err
	}
	comments, err := s.write(r, u, found...)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"startAt": startAt, "maxResults": maxResults, "total": total, "comments": comments})
	return nil
}

func (s *Service) get(w http.ResponseWriter, r *http.Request, u auth.User) error {
	issue, err := issues.Find(r, s.DB, u)
	if err != nil {
		return err
	}
	c, err := find(r, s.DB, u, issue.ID)
	if err != nil {
		return err
	}
	return s.reply(w, r, u, http.StatusOK, c)
}

// read returns the text of the comment in the request. Everything else is
// refused: a comment whose visibility was dropped would be shown to too many.
func read(w http.ResponseWriter, r *http.Request) (json.RawMessage, error) {
	in, err := httpapi.Read[map[string]json.RawMessage](w, r)
	if err != nil {
		return nil, err
	}
	errs := map[string]string{}
	for name, value := range in {
		switch {
		case name == "body" || string(value) == "null":
		case name == "visibility":
			errs[name] = "Comments can't be limited to a group or role. Everyone who can see the issue can read them."
		default:
			errs[name] = "This field doesn't exist or can't be set."
		}
	}
	body := in["body"]
	if body == nil || string(body) == "null" {
		errs["body"] = "Enter a comment."
	} else if message := issues.CheckDocument(body); message != "" {
		errs["body"] = message
	} else if empty(body) {
		errs["body"] = "Enter a comment."
	}
	if len(errs) > 0 {
		return nil, httpapi.Invalid(errs)
	}
	return body, nil
}

// empty reports whether a document has nothing but blank paragraphs.
func empty(body json.RawMessage) bool {
	var doc struct {
		Content []struct {
			Type    string `json:"type"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"content"`
	}
	if json.Unmarshal(body, &doc) != nil {
		return false
	}
	for _, block := range doc.Content {
		if block.Type != "paragraph" {
			return false
		}
		for _, part := range block.Content {
			if part.Type != "hardBreak" && (part.Type != "text" || strings.TrimSpace(part.Text) != "") {
				return false
			}
		}
	}
	return true
}

// change runs do in a transaction with the issue locked, and marks the issue
// as updated.
func (s *Service) change(r *http.Request, u auth.User, need access.Permission, do func(tx pgx.Tx, issue issues.Ref) error) error {
	return pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		issue, err := issues.FindToChange(r, tx, u, need)
		if err != nil {
			return err
		}
		if err := do(tx, issue); err != nil {
			return err
		}
		_, err = tx.Exec(r.Context(), `UPDATE issues SET updated_at = clock_timestamp()
			WHERE id = $1 AND `+access.VisibleIssue("issues", "$2"), issue.ID, u.AccountID)
		return err
	})
}

func (s *Service) add(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := read(w, r)
	if err != nil {
		return err
	}
	c := comment{author: u.AccountID}
	err = s.change(r, u, access.AddComments, func(tx pgx.Tx, issue issues.Ref) error {
		mentioned := issues.Mentioned(body, nil)
		if err := issues.AutoWatch(r.Context(), tx, u, issue.ID, append(mentioned, u.AccountID)...); err != nil {
			return err
		}
		c.issueID = issue.ID
		err := tx.QueryRow(r.Context(), `INSERT INTO comments (issue_id, author_account_id, body, created_at)
			SELECT id, $2, $3, clock_timestamp() FROM issues
			WHERE id = $1 AND `+access.VisibleIssue("issues", "$2")+` RETURNING id, body, created_at`, issue.ID, u.AccountID, body).Scan(&c.id, &c.body, &c.created)
		if err != nil {
			return err
		}
		return notifications.Send(r.Context(), tx, u.AccountID, issue.ID, notifications.Event{CommentID: c.id, Mentioned: mentioned})
	})
	if err != nil {
		return err
	}
	return s.reply(w, r, u, http.StatusCreated, c)
}

func (s *Service) edit(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := read(w, r)
	if err != nil {
		return err
	}
	var c comment
	err = s.change(r, u, access.EditOwnComments, func(tx pgx.Tx, issue issues.Ref) (err error) {
		if c, err = find(r, tx, u, issue.ID); err != nil {
			return err
		}
		if c.author != u.AccountID {
			return httpapi.Fail(http.StatusForbidden, "Only its author can edit a comment.")
		}
		mentioned := issues.Mentioned(body, c.body)
		err = tx.QueryRow(r.Context(), `UPDATE comments c SET body = $2, edited_at = clock_timestamp()
			FROM issues i WHERE c.id = $1 AND i.id = c.issue_id AND `+access.VisibleIssue("i", "$3")+` RETURNING c.body, c.edited_at`,
			c.id, body, u.AccountID).Scan(&c.body, &c.edited)
		if err != nil || len(mentioned) == 0 {
			return err
		}
		if err := issues.AutoWatch(r.Context(), tx, u, issue.ID, mentioned...); err != nil {
			return err
		}
		return notifications.Send(r.Context(), tx, u.AccountID, issue.ID, notifications.Event{CommentID: c.id, Mentioned: mentioned, Edited: true})
	})
	if err != nil {
		return err
	}
	return s.reply(w, r, u, http.StatusOK, c)
}

func (s *Service) remove(w http.ResponseWriter, r *http.Request, u auth.User) error {
	err := s.change(r, u, access.BrowseProjects, func(tx pgx.Tx, issue issues.Ref) error {
		c, err := find(r, tx, u, issue.ID)
		if err != nil {
			return err
		}
		if !issue.Grants.Can(access.DeleteAllComments) && (u.AccountID != c.author || !issue.Grants.Can(access.DeleteOwnComments)) {
			return access.Forbidden
		}
		_, err = tx.Exec(r.Context(), `DELETE FROM comments WHERE id = $1 AND issue_id = $2
			AND EXISTS (SELECT 1 FROM issues i WHERE i.id=$2 AND i.project_id=$3 AND `+access.VisibleIssue("i", "$4")+`)`, c.id, issue.ID, issue.ProjectID, u.AccountID)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
