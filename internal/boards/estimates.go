package boards

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/search"
)

// EstimateRoutes adds the operations about estimates.
func (s *Service) EstimateRoutes(mux *http.ServeMux) {
	const one = "/rest/agile/1.0/issue/{issueIdOrKey}/estimation"
	const project = "/rest/gidora/1/project/{projectIdOrKey}"
	mux.HandleFunc("GET "+one, s.Auth.Require(s.estimate))
	mux.HandleFunc("PUT "+one, s.Auth.Require(s.setEstimate))
	mux.HandleFunc("GET "+project+"/estimation", s.Auth.Require(s.estimation))
	mux.HandleFunc("PUT "+project+"/estimation", s.Auth.Require(s.setEstimation))
	mux.HandleFunc("GET "+project+"/backlog-estimates", s.Auth.Require(s.backlogEstimates))
}

// estimateField returns the field with the estimates of a project, or nil if it
// has none or the field is in the trash or doesn't exist there.
func (s *Service) estimateField(ctx context.Context, u auth.User, project int64) (*fields.Field, error) {
	var f fields.Field
	err := s.DB.QueryRow(ctx, `SELECT f.id, f.name FROM projects p JOIN custom_fields f ON f.id = p.estimate_field_id AND NOT f.trashed
			AND EXISTS (SELECT 1 FROM field_context(f.id, p.id, NULL))
		WHERE p.id = $1 AND p.id IN (SELECT visible_projects($2))`, project, u.AccountID).Scan(&f.ID, &f.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &f, err
}

func (s *Service) estimation(w http.ResponseWriter, r *http.Request, u auth.User) error {
	project, err := s.project(r, u)
	if err != nil {
		return err
	}
	current, err := s.estimateField(r.Context(), u, project)
	if err != nil {
		return err
	}
	out := api.EstimationSettings{Fields: []api.EstimateField{}}
	if current != nil {
		out.FieldId = new(current.Key())
	}
	all, err := fields.List(r.Context(), s.DB, nil)
	if err != nil {
		return err
	}
	ids := make([]int64, len(all))
	for n, f := range all {
		ids[n] = f.ID
	}
	uses, err := fields.ReadUses(r.Context(), s.DB, u.AccountID, []int64{project}, ids)
	if err != nil {
		return err
	}
	for _, f := range all {
		if f.Kind == "float" && slices.ContainsFunc(uses[project], func(use fields.Use) bool { return use.Field == f.ID }) {
			out.Fields = append(out.Fields, api.EstimateField{Id: f.Key(), Name: f.Name})
		}
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) setEstimation(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.Read[map[string]json.RawMessage](w, r)
	if err != nil {
		return err
	}
	wrong := httpapi.Invalid(map[string]string{"fieldId": "Choose a number field, or null for no estimates."})
	var key *string
	if raw, sent := body["fieldId"]; !sent || json.Unmarshal(raw, &key) != nil {
		return wrong
	}
	project, err := s.project(r, u)
	if err != nil {
		return err
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := access.Require(ctx, tx, u.AccountID, project, access.AdministerProjects); err != nil {
			return err
		}
		var id *int64
		if key != nil {
			// If it goes to the trash right now, estimates are off until it's back.
			err := tx.QueryRow(ctx, `SELECT id FROM custom_fields WHERE 'customfield_' || id = $1 AND kind = 'float' AND NOT trashed
				AND EXISTS (SELECT 1 FROM field_context(id, $2, NULL))`, *key, project).Scan(&id)
			if errors.Is(err, pgx.ErrNoRows) {
				return wrong
			}
			if err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, "UPDATE projects SET estimate_field_id = $2 WHERE id = $1", project, id)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// estimated returns the project and the field that the boardId of r stands for.
func (s *Service) estimated(r *http.Request, u auth.User) (int64, *fields.Field, error) {
	id, err := strconv.ParseInt(r.URL.Query().Get("boardId"), 10, 64)
	if err != nil {
		return 0, nil, httpapi.Fail(http.StatusBadRequest, "boardId must be the ID of a board.")
	}
	b, err := s.byID(r.Context(), u, id)
	if err != nil {
		return 0, nil, err
	}
	field, err := s.estimateField(r.Context(), u, b.ProjectID)
	if err == nil && field == nil {
		err = httpapi.Fail(http.StatusBadRequest, "This board has no field for estimates.")
	}
	return b.ProjectID, field, err
}

func (s *Service) estimate(w http.ResponseWriter, r *http.Request, u auth.User) error {
	project, field, err := s.estimated(r, u)
	if err != nil {
		return err
	}
	return s.writeEstimate(w, r, u, project, field)
}

func (s *Service) writeEstimate(w http.ResponseWriter, r *http.Request, u auth.User, project int64, field *fields.Field) error {
	value, err := s.Issues.Estimate(r, u, project, field.ID)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"fieldId": field.Key(), "value": value})
	return nil
}

func (s *Service) setEstimate(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.Read[map[string]json.RawMessage](w, r)
	if err != nil {
		return err
	}
	project, field, err := s.estimated(r, u)
	if err != nil {
		return err
	}
	var value *string
	if raw, sent := body["value"]; !sent || json.Unmarshal(raw, &value) != nil {
		return httpapi.Invalid(map[string]string{"value": "Send a number as text, or empty text for no estimate."})
	}
	text := ""
	if value != nil {
		text = strings.TrimSpace(*value)
	}
	if err := s.Issues.SetEstimate(r, u, project, field.Key(), text); err != nil {
		return err
	}
	return s.writeEstimate(w, r, u, project, field)
}

// columnEstimates adds up the estimates on the board, by position of the column.
func columnEstimates(ctx context.Context, db metadata.Querier, u auth.User, project int64, columns []api.BoardColumn, field *fields.Field, filter *search.Filter) (*api.Estimates, error) {
	if field == nil {
		return nil, nil
	}
	and, args, err := filter.After(4)
	if err != nil {
		return nil, err
	}
	statuses, places := []string{}, []int{}
	for n, c := range columns {
		for _, id := range c.Statuses {
			statuses, places = append(statuses, id), append(places, n)
		}
	}
	rows, err := db.Query(ctx, `SELECT c.place::text, `+issues.EstimateSum+`
		FROM issues i JOIN unnest($3::text[], $4::int[]) AS c(status, place) ON c.status = i.status_id::text
		LEFT JOIN custom_values v ON v.issue_id = i.id AND v.field_id = $5 AND `+fields.Exists("v.field_id", "i")+`
		WHERE i.project_id = $2 AND `+access.InProject("i")+` AND `+access.VisibleIssue("i", "$1")+onBoard+and+`
		GROUP BY c.place`, append([]any{u.AccountID, project, statuses, places, field.ID}, args...)...)
	if err != nil {
		return nil, err
	}
	sums, err := issues.ReadSums(rows)
	return &api.Estimates{Field: api.EstimateField{Id: field.Key(), Name: field.Name}, Sums: sums}, err
}

func (s *Service) backlogEstimates(w http.ResponseWriter, r *http.Request, u auth.User) error {
	project, err := s.project(r, u)
	if err != nil {
		return err
	}
	field, err := s.estimateField(r.Context(), u, project)
	if err != nil {
		return err
	}
	var out api.BacklogEstimates
	if field != nil {
		sums, err := issues.BacklogSums(r.Context(), s.DB, u, project, field.ID)
		if err != nil {
			return err
		}
		out.Estimates = &api.Estimates{Field: api.EstimateField{Id: field.Key(), Name: field.Name}, Sums: sums}
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}
