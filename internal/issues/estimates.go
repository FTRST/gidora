package issues

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
)

// Estimate returns the number in a field of the issue that r names, or nil if
// it has none. An issue of another project doesn't exist here.
func (s *Service) Estimate(r *http.Request, u auth.User, project, field int64) (*string, error) {
	i, err := find(r, s.DB, u)
	if err != nil {
		return nil, err
	}
	if i.projectID != project {
		return nil, errNotFound
	}
	data, err := readValues(r.Context(), s.DB, u.AccountID, []int64{i.id}, []int64{field})
	if err != nil || len(data[i.id][field]) == 0 {
		return nil, err
	}
	return data[i.id][field][0].Amount, nil
}

// SetEstimate changes that number like any other edit of the issue. Empty text
// clears it.
func (s *Service) SetEstimate(r *http.Request, u auth.User, project int64, key, text string) error {
	if i, err := find(r, s.DB, u); err != nil {
		return err
	} else if i.projectID != project {
		return errNotFound
	}
	value := json.RawMessage("null")
	if text != "" {
		value = json.RawMessage(text)
		if _, ok := Decimal(text); !ok || !json.Valid(value) {
			return httpapi.Invalid(map[string]string{"value": "Enter a finite number with at most 15 significant digits."})
		}
	}
	return s.change(r, u, input{Fields: map[string]json.RawMessage{key: value}})
}

// EstimateSum is SQL for the sum of a number field, and for how many issues have
// none. It needs the custom values of the field as v, joined to the left.
// The join leaves out values that are hidden, see fields.Exists.
const EstimateSum = "trim_scale(coalesce(sum(v.amount), 0))::text, count(*) - count(v.amount)"

// BacklogSums adds up a number field for each list of the backlog page, by sprint
// ID, or 0 for the backlog. A list without issues is left out.
func BacklogSums(ctx context.Context, db metadata.Querier, viewer auth.User, project, field int64) (map[string]api.EstimateSum, error) {
	rows, err := db.Query(ctx, `SELECT coalesce(i.sprint_id, 0)::text, `+EstimateSum+`
		FROM issues i JOIN projects p ON p.id = i.project_id JOIN statuses st ON st.id = i.status_id
		LEFT JOIN custom_values v ON v.issue_id = i.id AND v.field_id = $3 AND `+fields.Exists("v.field_id", "i")+`
		WHERE i.project_id = $2 AND `+access.InProject("i")+` AND `+access.VisibleIssue("i", "$1")+`
		AND NOT `+Follows("i")+`
		AND CASE WHEN EXISTS (SELECT 1 FROM sprints WHERE project_id = $2)
			THEN i.sprint_id IS NOT NULL OR NOT `+leftOut+`
			ELSE i.in_backlog END
		GROUP BY i.sprint_id`, viewer.AccountID, project, field)
	if err != nil {
		return nil, err
	}
	return ReadSums(rows)
}

// ReadSums reads rows with a key and an EstimateSum.
func ReadSums(rows pgx.Rows) (map[string]api.EstimateSum, error) {
	out := map[string]api.EstimateSum{}
	var key string
	var sum api.EstimateSum
	_, err := pgx.ForEachRow(rows, []any{&key, &sum.Sum, &sum.Missing}, func() error {
		out[key] = sum
		return nil
	})
	return out, err
}
