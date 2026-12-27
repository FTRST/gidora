package properties

import (
	"net/http"
	"net/url"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/events"
	"github.com/occupysaas/gidora/internal/issues"
)

// issueOf returns the ID of the issue that r names, if u can see it.
func issueOf(r *http.Request, db querier, u auth.User) (int64, error) {
	ref, err := issues.Find(r, db, u)
	return ref.ID, err
}

func issueLink(r *http.Request, origin string) func(key string) string {
	return func(key string) string {
		return origin + r.URL.Path + "/" + url.PathEscape(key)
	}
}

func (s *Service) issueKeys(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := issueOf(r, s.DB, u)
	if err != nil {
		return err
	}
	return s.replyKeys(w, r, issueProps, id, issueLink(r, s.Auth.Origin(r)))
}

// GetIssue answers getIssueProperty. Its route is shared with one comment, so
// internal/server/server.go sets propertyKey before it is called.
func (s *Service) GetIssue(w http.ResponseWriter, r *http.Request, u auth.User) error {
	key, err := pathKey(r)
	if err != nil {
		return err
	}
	id, err := issueOf(r, s.DB, u)
	if err != nil {
		return err
	}
	return s.replyProperty(w, r, issueProps, id, key)
}

func (s *Service) setIssue(w http.ResponseWriter, r *http.Request, u auth.User) error {
	key, err := pathKey(r)
	if err != nil {
		return err
	}
	value, err := readValue(w, r)
	if err != nil {
		return err
	}
	var created bool
	err = pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		ref, err := issues.FindToChange(r, tx, u, access.EditIssues)
		if err != nil {
			return err
		}
		created, err = setProperty(r.Context(), tx, issueProps, ref.ID, key, value, u.AccountID)
		if err != nil {
			return err
		}
		return events.Queue(r.Context(), tx, events.Event{Kind: events.PropertySet, Actor: u.AccountID, Issue: ref.ID, Property: key})
	})
	if err != nil {
		return err
	}
	replySet(w, key, value, created)
	return nil
}

func (s *Service) deleteIssue(w http.ResponseWriter, r *http.Request, u auth.User) error {
	key, err := pathKey(r)
	if err != nil {
		return err
	}
	err = pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		ref, err := issues.FindToChange(r, tx, u, access.EditIssues)
		if err != nil {
			return err
		}
		found, err := deleteProperty(r.Context(), tx, issueProps, ref.ID, key)
		if err != nil {
			return err
		}
		if !found {
			return missingProperty
		}
		return events.Queue(r.Context(), tx, events.Event{Kind: events.PropertyDeleted, Actor: u.AccountID, Issue: ref.ID, Property: key})
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
