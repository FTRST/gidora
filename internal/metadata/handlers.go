package metadata

import (
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

// Service answers the operations that list what every project shares.
type Service struct {
	DB   Querier
	Auth *auth.Service
}

// Routes adds the operations.
func (s *Service) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /rest/api/3/issuetype", s.Auth.Require(s.types))
	mux.HandleFunc("GET /rest/api/3/status", s.Auth.Require(s.statuses))
	mux.HandleFunc("GET /rest/api/3/statuscategory", s.Auth.Require(list(s, categoriesAPI)))
	mux.HandleFunc("GET /rest/api/3/priority/search", s.Auth.Require(s.priorities))
	mux.HandleFunc("GET /rest/api/3/resolution/search", s.Auth.Require(s.resolutions))
}

func list[T any](s *Service, all func(origin string) []T) func(http.ResponseWriter, *http.Request, auth.User) error {
	return func(w http.ResponseWriter, r *http.Request, _ auth.User) error {
		httpapi.JSON(w, http.StatusOK, all(s.Auth.Origin(r)))
		return nil
	}
}

func (s *Service) types(w http.ResponseWriter, r *http.Request, u auth.User) error {
	all, err := ReadTypes(r.Context(), s.DB, u.AccountID)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, TypesAPI(all, s.Auth.Origin(r)))
	return nil
}

func (s *Service) statuses(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	all, err := StatusesAPI(r.Context(), s.DB, s.Auth.Origin(r))
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, all)
	return nil
}

func categoriesAPI(origin string) []api.StatusCategory {
	out := make([]api.StatusCategory, len(Categories))
	for i, c := range Categories {
		out[i] = c.API(origin)
	}
	return out
}

// search returns the entries that the id and onlyDefault parameters allow.
func search(r *http.Request, all []Entry, defaultID int) ([]Entry, error) {
	q := r.URL.Query()
	onlyDefault, err := httpapi.Bool(q, "onlyDefault")
	if err != nil {
		return nil, err
	}
	var found []Entry
	for _, e := range all {
		if (!q.Has("id") || slices.Contains(q["id"], strconv.Itoa(e.ID))) && (!onlyDefault || e.ID == defaultID) {
			found = append(found, e)
		}
	}
	return found, nil
}

func (s *Service) priorities(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	startAt, maxResults, err := httpapi.Page(r.URL.Query(), 50, 100)
	if err != nil {
		return err
	}
	found, err := search(r, Priorities, PriorityMedium)
	if err != nil {
		return err
	}
	name := strings.ToLower(r.URL.Query().Get("priorityName"))
	found = slices.DeleteFunc(found, func(e Entry) bool { return !strings.Contains(strings.ToLower(e.Name), name) })
	origin, total, values := s.Auth.Origin(r), int64(len(found)), []api.Priority{}
	for _, e := range httpapi.Slice(found, startAt, maxResults) {
		values = append(values, PriorityAPI(e, origin))
	}
	self, next, last := httpapi.PageLinks(r, origin, startAt, maxResults, len(values), total)
	httpapi.JSON(w, http.StatusOK, api.PageBeanPriority{
		Self: self, NextPage: next, IsLast: last, StartAt: &startAt, MaxResults: &maxResults, Total: &total, Values: &values,
	})
	return nil
}

func (s *Service) resolutions(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	startAt, maxResults, err := httpapi.Page(r.URL.Query(), 50, 100)
	if err != nil {
		return err
	}
	all, err := ReadResolutions(r.Context(), s.DB)
	if err != nil {
		return err
	}
	entries := make([]Entry, len(all))
	for n, e := range all {
		entries[n] = e.Entry
	}
	defaultID := DefaultResolution(all).ID
	found, err := search(r, entries, defaultID)
	if err != nil {
		return err
	}
	origin, total, values := s.Auth.Origin(r), int64(len(found)), []api.ResolutionJsonBean{}
	for _, e := range httpapi.Slice(found, startAt, maxResults) {
		values = append(values, api.ResolutionJsonBean{
			Self: ptr(resolutionLink(origin, e)), Id: ptr(strconv.Itoa(e.ID)), Name: &e.Name, Description: &e.Description, Default: ptr(e.ID == defaultID),
		})
	}
	self, next, last := httpapi.PageLinks(r, origin, startAt, maxResults, len(values), total)
	httpapi.JSON(w, http.StatusOK, api.PageBeanResolutionJsonBean{
		Self: self, NextPage: next, IsLast: last, StartAt: &startAt, MaxResults: &maxResults, Total: &total, Values: &values,
	})
	return nil
}
