package boards

import (
	"net/http"

	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
)

func (s *Service) epicRoutes(mux *http.ServeMux) {
	const epic = "/rest/agile/1.0/epic/{epicIdOrKey}"
	mux.HandleFunc("GET "+path+"/{boardId}/epic", s.Auth.Require(s.epics))
	mux.HandleFunc("GET "+epic, s.Auth.Require(s.epic))
	mux.HandleFunc("POST "+epic+"/issue", s.Auth.Require(func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		return s.Issues.SetEpic(w, r, u, r.PathValue("epicIdOrKey"))
	}))
	mux.HandleFunc("POST /rest/agile/1.0/epic/none/issue", s.Auth.Require(func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		return s.Issues.SetEpic(w, r, u, "")
	}))
	mux.HandleFunc("GET /rest/software/1.0/epic/{epicIdOrKey}/issue", s.Auth.Require(s.epicIssues))
}

// epics lists the epics of the project, also those that the filter of the board
// leaves out.
func (s *Service) epics(w http.ResponseWriter, r *http.Request, u auth.User) error {
	b, err := s.find(r, u)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	start, size, err := httpapi.Page(q, 50, 100)
	if err != nil {
		return err
	}
	var done *bool
	switch q.Get("done") {
	case "":
	case "true":
		done = new(true)
	case "false":
		done = new(false)
	default:
		return httpapi.Fail(http.StatusBadRequest, "done must be true or false.")
	}
	found, total, err := issues.Epics(r.Context(), s.DB, u, b.ProjectID, done, start, size)
	if err != nil {
		return err
	}
	values := make([]map[string]any, len(found))
	for i, epic := range found {
		values[i] = epic.API(s.Auth.Origin(r))
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"values": values, "startAt": start, "maxResults": size, "total": total, "isLast": start+int64(len(values)) >= total})
	return nil
}

func (s *Service) epic(w http.ResponseWriter, r *http.Request, u auth.User) error {
	epic, err := issues.FindEpic(r.Context(), s.DB, u, r.PathValue("epicIdOrKey"))
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, epic.API(s.Auth.Origin(r)))
	return nil
}

func (s *Service) epicIssues(w http.ResponseWriter, r *http.Request, u auth.User) error {
	epic, err := issues.FindEpic(r.Context(), s.DB, u, r.PathValue("epicIdOrKey"))
	if err != nil {
		return err
	}
	return s.page(w, r, u, board{ProjectID: epic.ProjectID}, issues.Place{Epic: epic.ID})
}
