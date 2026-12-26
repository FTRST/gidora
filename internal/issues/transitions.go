package issues

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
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
	all, err := available(r.Context(), s.DB, u, i, false)
	if err != nil {
		return err
	}
	out := []api.IssueTransition{}
	yes, no := true, false
	for _, entry := range all {
		status := entry.target.API(s.Auth.Origin(r))
		if q.Has("transitionId") && q.Get("transitionId") != entry.id {
			continue
		}
		t := api.IssueTransition{Id: &entry.id, Name: &entry.name, To: &status, IsAvailable: &yes, IsGlobal: &entry.global, HasScreen: &no, IsInitial: &no, IsConditional: &entry.conditional}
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

type move struct {
	id, name            string
	global, conditional bool
	target              metadata.Status
}

func lockWorkflow(ctx context.Context, tx pgx.Tx, u auth.User, project int64) error {
	_, err := tx.Exec(ctx, `SELECT FROM workflows w JOIN projects p ON p.workflow_id=w.id
		WHERE p.id = $1 AND p.id IN (SELECT visible_projects($2)) FOR SHARE OF w`, project, u.AccountID)
	return err
}

// available returns the moves that u may make now. Everything that lets a person
// change a status must ask it, under the locks of writable.
func available(ctx context.Context, db metadata.Querier, u auth.User, i issue, initial bool) ([]move, error) {
	// Read the current status and the moves in one snapshot, even on GET.
	rows, err := db.Query(ctx, `SELECT t->>'id', t->>'name', t->>'type' = 'GLOBAL', NULLIF(t->'conditions', 'null') IS NOT NULL,
        s.id, s.name, s.description, s.category::text
    FROM projects p JOIN workflows w ON w.id = p.workflow_id
    LEFT JOIN issues i ON i.project_id = p.id AND i.id = $3 AND `+access.VisibleIssue("i", "$2")+`
    CROSS JOIN LATERAL jsonb_array_elements(w.transitions) WITH ORDINALITY AS moves(t,n)
    CROSS JOIN LATERAL (SELECT t #> '{conditions,conditions,0,parameters}' AS who) AS rule
    JOIN statuses s ON s.id = (t->>'toStatusReference')::integer
    WHERE p.id = $1 AND p.id IN (SELECT visible_projects($2))
      AND CASE WHEN $4 THEN t->>'type' = 'INITIAL'
        ELSE s.id <> i.status_id AND (t->>'type' = 'GLOBAL'
          OR t->'links' @> jsonb_build_array(jsonb_build_object('fromStatusReference', i.status_id::text)))
        END
      AND ($4 OR $5 OR EXISTS (SELECT 1 FROM project_permissions g
        WHERE g.project_id = p.id AND g.account_id = $2 AND g.permission = $6)
        OR EXISTS (SELECT 1 FROM issue_permissions g
          WHERE g.issue_id = i.id AND g.account_id = $2 AND g.permission = $6))
      AND (NULLIF(t->'conditions', 'null') IS NULL
        OR i.assignee_account_id = $2 AND 'allow-assignee' = ANY(string_to_array(who->>'accountIds', ','))
        OR i.reporter_account_id = $2 AND 'allow-reporter' = ANY(string_to_array(who->>'accountIds', ','))
        OR EXISTS (SELECT 1 FROM project_roles r WHERE r.project_id = p.id AND r.account_id = $2
          AND r.role_id::text = ANY(string_to_array(who->>'roleIds', ','))))
    ORDER BY n`, i.projectID, u.AccountID, i.id, initial, access.TransitionIssues.Allows(u.Administrator, nil), access.TransitionIssues)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (m move, err error) {
		err = row.Scan(&m.id, &m.name, &m.global, &m.conditional, &m.target.ID, &m.target.Name, &m.target.Description, &m.target.Category)
		return m, err
	})
}
