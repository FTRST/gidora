package properties

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

// checkProperties checks the keys and values of a bulk request. count names the
// field of the body that holds the properties.
func checkProperties(in map[string]json.RawMessage, count string) (map[string]json.RawMessage, map[string]string) {
	errs := map[string]string{}
	out := map[string]json.RawMessage{}
	if len(in) == 0 {
		errs[count] = "Send at least one property."
	} else if len(in) > 10 {
		errs["propertyKey"] = "Send at most 10 properties at once."
	}
	for key, raw := range in {
		if problem := checkKey(key); problem != "" {
			errs["propertyKey"] = problem
			continue
		}
		value, problem := compactValue(raw)
		if problem != "" {
			errs["value"] = problem
			continue
		}
		out[key] = value
	}
	return out, errs
}

func hasDuplicates(ids []int64) bool {
	seen := map[int64]bool{}
	for _, id := range ids {
		if seen[id] {
			return true
		}
		seen[id] = true
	}
	return false
}

// editable returns the issues among ids that u can see and edit. Hidden,
// missing and uneditable IDs are left out.
func editable(ctx context.Context, tx pgx.Tx, u auth.User, ids []int64) ([]int64, error) {
	rows, err := tx.Query(ctx, `SELECT i.id FROM issues i WHERE i.id = ANY($2::bigint[])
		AND `+access.VisibleIssue("i", "$1")+`
		AND ($3 OR EXISTS (SELECT 1 FROM project_permissions g WHERE g.project_id = i.project_id AND g.account_id = $1 AND g.permission = $4)
			OR EXISTS (SELECT 1 FROM issue_permissions g WHERE g.issue_id = i.id AND g.account_id = $1 AND g.permission = $4))
		ORDER BY i.id`, u.AccountID, ids, access.EditIssues.Allows(u.Administrator, nil), string(access.EditIssues))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

func lockIssues(ctx context.Context, tx pgx.Tx, u auth.User, ids []int64) error {
	_, err := tx.Exec(ctx, "SELECT FROM issues i WHERE i.id = ANY($2::bigint[]) AND "+access.VisibleIssue("i", "$1")+" ORDER BY i.id FOR UPDATE", u.AccountID, ids)
	return err
}

type bulkList struct {
	EntitiesIds []int64                    `json:"entitiesIds"`
	Properties  map[string]json.RawMessage `json:"properties"`
}

func (s *Service) bulkSetList(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[bulkList](w, r)
	if err != nil {
		return err
	}
	errs := map[string]string{}
	switch {
	case len(in.EntitiesIds) == 0:
		errs["entitiesIds"] = "Name at least one issue."
	case len(in.EntitiesIds) > 10000:
		errs["entitiesIds"] = "Name at most 10,000 issues."
	case hasDuplicates(in.EntitiesIds):
		errs["entitiesIds"] = "Name each issue once."
	}
	values, problems := checkProperties(in.Properties, "properties")
	for field, message := range problems {
		errs[field] = message
	}
	if len(errs) > 0 {
		return httpapi.Invalid(errs)
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		ids, err := editable(ctx, tx, u, in.EntitiesIds)
		if err != nil {
			return err
		}
		if err := lockIssues(ctx, tx, u, ids); err != nil {
			return err
		}
		for _, id := range ids {
			for key, value := range values {
				if _, err := setProperty(ctx, tx, issueProps, id, key, value, u.AccountID); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return s.replyTask(w, r, "issue-properties")
}

type multiUpdate struct {
	IssueID    int64                      `json:"issueID"`
	Properties map[string]json.RawMessage `json:"properties"`
}

type bulkMulti struct {
	Issues []multiUpdate `json:"issues"`
}

func (s *Service) bulkSetByIssue(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[bulkMulti](w, r)
	if err != nil {
		return err
	}
	errs := map[string]string{}
	if len(in.Issues) == 0 {
		errs["issues"] = "Name at least one issue."
	} else if len(in.Issues) > 100 {
		errs["issues"] = "Name at most 100 issues."
	}
	values := map[int64]map[string]json.RawMessage{}
	var order []int64
	for _, item := range in.Issues {
		if item.IssueID <= 0 {
			errs["issueID"] = "Send the ID of each issue."
			continue
		}
		found, problems := checkProperties(item.Properties, "properties")
		for field, message := range problems {
			errs[field] = message
		}
		if len(problems) > 0 {
			continue
		}
		if _, seen := values[item.IssueID]; !seen {
			order = append(order, item.IssueID)
		}
		values[item.IssueID] = found
	}
	if len(errs) > 0 {
		return httpapi.Invalid(errs)
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		ids, err := editable(ctx, tx, u, order)
		if err != nil {
			return err
		}
		allowed := map[int64]bool{}
		for _, id := range ids {
			allowed[id] = true
		}
		if err := lockIssues(ctx, tx, u, ids); err != nil {
			return err
		}
		for _, id := range order {
			if !allowed[id] {
				continue
			}
			for key, value := range values[id] {
				if _, err := setProperty(ctx, tx, issueProps, id, key, value, u.AccountID); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return s.replyTask(w, r, "issue-properties-multi")
}

type deleteFilter struct {
	CurrentValue json.RawMessage `json:"currentValue"`
	EntityIds    []int64         `json:"entityIds"`
}

// BulkDelete answers bulkDeleteIssueProperty. Its route is shared with
// removeWatcher, so internal/server/server.go sets propertyKey before it is
// called.
func (s *Service) BulkDelete(w http.ResponseWriter, r *http.Request, u auth.User) error {
	key, err := pathKey(r)
	if err != nil {
		return err
	}
	in, err := httpapi.Read[deleteFilter](w, r)
	if err != nil {
		return err
	}
	errs := map[string]string{}
	hasValue := len(in.CurrentValue) > 0
	switch {
	case len(in.EntityIds) == 0 && !hasValue:
		errs["entityIds"] = "Name issues or a currentValue to match."
	case hasDuplicates(in.EntityIds):
		errs["entityIds"] = "Name each issue once."
	}
	if len(errs) > 0 {
		return httpapi.Invalid(errs)
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		args := []any{u.AccountID, key, access.EditIssues.Allows(u.Administrator, nil), string(access.EditIssues), in.EntityIds}
		sql := `DELETE FROM issue_properties p USING issues i
			WHERE p.issue_id = i.id AND p.key = $2 AND ` + access.VisibleIssue("i", "$1") + `
			AND ($3 OR EXISTS (SELECT 1 FROM project_permissions g WHERE g.project_id = i.project_id AND g.account_id = $1 AND g.permission = $4)
				OR EXISTS (SELECT 1 FROM issue_permissions g WHERE g.issue_id = i.id AND g.account_id = $1 AND g.permission = $4))
			AND (coalesce(cardinality($5::bigint[]), 0) = 0 OR i.id = ANY($5))`
		if hasValue {
			sql += ` AND p.value = $6::jsonb`
			args = append(args, string(in.CurrentValue))
		}
		_, err := tx.Exec(ctx, sql, args...)
		return err
	})
	if err != nil {
		return err
	}
	return s.replyTask(w, r, key)
}

type setFilter struct {
	CurrentValue json.RawMessage `json:"currentValue"`
	EntityIds    []int64         `json:"entityIds"`
	HasProperty  *bool           `json:"hasProperty"`
}

type bulkSet struct {
	Expression *string         `json:"expression"`
	Filter     *setFilter      `json:"filter"`
	Value      json.RawMessage `json:"value"`
}

// BulkSet answers bulkSetIssueProperty. Its route is shared with assignIssue,
// so internal/server/server.go sets propertyKey before it is called.
func (s *Service) BulkSet(w http.ResponseWriter, r *http.Request, u auth.User) error {
	key, err := pathKey(r)
	if err != nil {
		return err
	}
	in, err := httpapi.Read[bulkSet](w, r)
	if err != nil {
		return err
	}
	errs := map[string]string{}
	if in.Expression != nil {
		errs["expression"] = "Jira expressions are not supported here."
	}
	value, problem := compactValue(in.Value)
	if problem != "" {
		errs["value"] = problem
	}
	if in.Filter == nil {
		errs["filter"] = "Name issues or a value to match."
	} else {
		f := in.Filter
		hasValue := len(f.CurrentValue) > 0
		switch {
		case len(f.EntityIds) == 0 && !hasValue && f.HasProperty == nil:
			errs["filter"] = "Name issues, a value to match or hasProperty."
		case hasDuplicates(f.EntityIds):
			errs["filter"] = "Name each issue once."
		case f.HasProperty != nil && !*f.HasProperty && hasValue:
			errs["filter"] = "currentValue needs hasProperty to be true."
		}
	}
	if len(errs) > 0 {
		return httpapi.Invalid(errs)
	}
	f := in.Filter
	hasValue := len(f.CurrentValue) > 0
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		// The key is the fifth parameter, and only when a property condition
		// names it; without one the database would not know its type.
		args := []any{u.AccountID, access.EditIssues.Allows(u.Administrator, nil), string(access.EditIssues), f.EntityIds}
		keyRef := ""
		if hasValue || f.HasProperty != nil {
			args = append(args, key)
			keyRef = "$5"
		}
		sql := `SELECT i.id FROM issues i WHERE ` + access.VisibleIssue("i", "$1") + `
			AND ($2 OR EXISTS (SELECT 1 FROM project_permissions g WHERE g.project_id = i.project_id AND g.account_id = $1 AND g.permission = $3)
				OR EXISTS (SELECT 1 FROM issue_permissions g WHERE g.issue_id = i.id AND g.account_id = $1 AND g.permission = $3))
			AND (coalesce(cardinality($4::bigint[]), 0) = 0 OR i.id = ANY($4))`
		if hasValue {
			sql += ` AND EXISTS (SELECT 1 FROM issue_properties p WHERE p.issue_id = i.id AND p.key = ` + keyRef + ` AND p.value = $6::jsonb)`
			args = append(args, string(f.CurrentValue))
		}
		if f.HasProperty != nil {
			if *f.HasProperty {
				sql += ` AND EXISTS (SELECT 1 FROM issue_properties p WHERE p.issue_id = i.id AND p.key = ` + keyRef + `)`
			} else {
				sql += ` AND NOT EXISTS (SELECT 1 FROM issue_properties p WHERE p.issue_id = i.id AND p.key = ` + keyRef + `)`
			}
		}
		sql += " ORDER BY i.id"
		rows, err := tx.Query(ctx, sql, args...)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return err
		}
		if err := lockIssues(ctx, tx, u, ids); err != nil {
			return err
		}
		for _, id := range ids {
			if _, err := setProperty(ctx, tx, issueProps, id, key, value, u.AccountID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return s.replyTask(w, r, key)
}
