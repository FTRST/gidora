package properties

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

var missingComment = httpapi.Fail(http.StatusNotFound, "The comment was not found.")

// commentRef is a comment that u can see, with what a change needs.
type commentRef struct {
	id, issueID, projectID int64
	author                 string
	visibility             string
	value, identifier      string // of the role or group that limits it
}

// groups returns what names the group that limits the comment, for locks.
func (c commentRef) groups() []string {
	if c.visibility != "group" {
		return nil
	}
	return []string{c.value, c.identifier}
}

// findComment returns the comment that r names, if u can see it and its issue.
func findComment(ctx context.Context, db querier, u auth.User, idText string) (commentRef, error) {
	id, err := strconv.ParseInt(idText, 10, 64)
	if err != nil {
		return commentRef{}, missingComment
	}
	var c commentRef
	err = db.QueryRow(ctx, `SELECT c.id, c.issue_id, i.project_id, c.author_account_id, coalesce(c.visibility, ''),
			coalesce(r.name, g.name, ''), coalesce(r.name, g.id::text, '')
		FROM comments c JOIN issues i ON i.id = c.issue_id
		LEFT JOIN roles r ON r.id = c.role_id LEFT JOIN groups g ON g.id = c.group_id
		WHERE c.id = $2 AND `+access.VisibleIssue("i", "$1")+` AND `+access.VisibleComment("c", "i", "$1"),
		u.AccountID, id).Scan(&c.id, &c.issueID, &c.projectID, &c.author, &c.visibility, &c.value, &c.identifier)
	if errors.Is(err, pgx.ErrNoRows) {
		return commentRef{}, missingComment
	}
	return c, err
}

func commentLink(r *http.Request, origin string) func(key string) string {
	return func(key string) string {
		return origin + r.URL.Path + "/" + url.PathEscape(key)
	}
}

func (s *Service) commentKeys(w http.ResponseWriter, r *http.Request, u auth.User) error {
	c, err := findComment(r.Context(), s.DB, u, r.PathValue("commentId"))
	if err != nil {
		return err
	}
	return s.replyKeys(w, r, commentProps, c.id, commentLink(r, s.Auth.Origin(r)))
}

func (s *Service) getComment(w http.ResponseWriter, r *http.Request, u auth.User) error {
	key, err := pathKey(r)
	if err != nil {
		return err
	}
	c, err := findComment(r.Context(), s.DB, u, r.PathValue("commentId"))
	if err != nil {
		return err
	}
	return s.replyProperty(w, r, commentProps, c.id, key)
}

// commentChange runs do with the comment and its issue locked, after checking
// that u can see the comment and holds what the comment grants in its project.
func (s *Service) commentChange(r *http.Request, u auth.User, do func(tx pgx.Tx, c commentRef, grants access.Grants) error) error {
	ctx := r.Context()
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		seen, err := findComment(ctx, tx, u, r.PathValue("commentId"))
		if err != nil {
			return err
		}
		grants, err := access.RequireOnIssue(ctx, tx, u.AccountID, seen.projectID, seen.issueID, access.BrowseProjects, seen.groups()...)
		if err != nil {
			return err
		}
		// Read the comment again after RequireOnIssue has locked its issue.
		c, err := findComment(ctx, tx, u, r.PathValue("commentId"))
		if err != nil {
			return err
		}
		return do(tx, c, grants)
	})
}

func (s *Service) setComment(w http.ResponseWriter, r *http.Request, u auth.User) error {
	key, err := pathKey(r)
	if err != nil {
		return err
	}
	value, err := readValue(w, r)
	if err != nil {
		return err
	}
	var created bool
	err = s.commentChange(r, u, func(tx pgx.Tx, c commentRef, grants access.Grants) error {
		if c.author != u.AccountID || !grants.Can(access.EditOwnComments) {
			return access.Forbidden
		}
		var err error
		created, err = setProperty(r.Context(), tx, commentProps, c.id, key, value, u.AccountID)
		return err
	})
	if err != nil {
		return err
	}
	replySet(w, key, value, created)
	return nil
}

func (s *Service) deleteComment(w http.ResponseWriter, r *http.Request, u auth.User) error {
	key, err := pathKey(r)
	if err != nil {
		return err
	}
	err = s.commentChange(r, u, func(tx pgx.Tx, c commentRef, grants access.Grants) error {
		if !grants.Can(access.DeleteAllComments) && (u.AccountID != c.author || !grants.Can(access.DeleteOwnComments)) {
			return access.Forbidden
		}
		found, err := deleteProperty(r.Context(), tx, commentProps, c.id, key)
		if err != nil {
			return err
		}
		if !found {
			return missingProperty
		}
		return nil
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
