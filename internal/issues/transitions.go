package issues

import (
	"encoding/json"
	"net/http"
	"net/url"

	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
)

// MoveRoutes registers the operations for moving issues.
func (s *Service) MoveRoutes(mux *http.ServeMux) {
	const path = "/rest/api/3/issue/{issueIdOrKey}/transitions"
	mux.HandleFunc("GET "+path, s.Auth.Require(s.transitions))
	mux.HandleFunc("POST "+path, s.Auth.Require(s.transition))
	mux.HandleFunc("PUT /rest/agile/1.0/issue/rank", s.Auth.Require(s.rank))
}

func (s *Service) transitions(w http.ResponseWriter, r *http.Request, u auth.User) error {
	i, err := find(r, s.DB, u)
	if err != nil {
		return err
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return httpapi.Fail(http.StatusBadRequest, "Invalid transition query.")
	}
	for key, values := range q {
		valid := len(values) == 1
		switch key {
		case "transitionId":
		case "expand":
			valid = valid && values[0] == "transitions.fields"
		case "skipRemoteOnlyCondition", "sortByOpsBarAndStatus", "includeUnavailableTransitions":
			valid = valid && (values[0] == "true" || values[0] == "false")
		default:
			valid = false
		}
		if !valid {
			return httpapi.Fail(http.StatusBadRequest, "Unsupported transition query.")
		}
	}
	all, err := metadata.ReadStatuses(r.Context(), s.DB)
	if err != nil {
		return err
	}
	out := []api.IssueTransition{}
	yes, no := true, false
	for _, entry := range all {
		status := entry.API(s.Auth.Origin(r))
		if entry.ID == i.status.ID || q.Has("transitionId") && q.Get("transitionId") != *status.Id {
			continue
		}
		t := api.IssueTransition{Id: status.Id, Name: status.Name, To: &status, IsAvailable: &yes, IsGlobal: &yes, HasScreen: &no, IsInitial: &no, IsConditional: &no}
		if q.Has("expand") {
			t.Fields = &map[string]api.FieldMetadata{}
		}
		out = append(out, t)
	}
	httpapi.JSON(w, http.StatusOK, api.Transitions{Transitions: &out})
	return nil
}

func (s *Service) transition(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.Read[map[string]json.RawMessage](w, r)
	if err != nil {
		return err
	}
	invalid := httpapi.Invalid(map[string]string{"transition": "Send only a transition with its ID."})
	q, err := url.ParseQuery(r.URL.RawQuery)
	prefer := q.Get("preferFieldAssociatedErrors")
	if err != nil || len(q) > 0 && (len(q) != 1 || len(q["preferFieldAssociatedErrors"]) != 1 || prefer != "true" && prefer != "false") {
		return invalid
	}
	var target struct {
		ID string `json:"id"` // clients also send its name and more
	}
	if json.Unmarshal(body["transition"], &target) != nil || target.ID == "" {
		return invalid
	}
	// Some clients always send these. Anything in them would be lost.
	for name, value := range body {
		var edits map[string]json.RawMessage
		if name != "transition" && (name != "fields" && name != "update" || json.Unmarshal(value, &edits) != nil || len(edits) > 0) {
			return invalid
		}
	}
	if err := s.change(r, u, input{transition: target.ID}); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
