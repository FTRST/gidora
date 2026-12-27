package properties

import (
	"context"
	"encoding/json"
	"maps"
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

// editable locks and returns the issues among ids that u can see and edit. Hidden,
// missing, archived and uneditable IDs are left out.
func editable(ctx context.Context, tx pgx.Tx, u auth.User, ids []int64) ([]int64, error) {
	rows, err := tx.Query(ctx, `SELECT i.id FROM issues i WHERE i.id = ANY($2::bigint[])
		AND `+access.VisibleIssue("i", "$1")+` AND `+access.Listed("i")+`
		AND ($3 OR EXISTS (SELECT 1 FROM project_permissions g WHERE g.project_id = i.project_id AND g.account_id = $1 AND g.permission = $4)
			OR EXISTS (SELECT 1 FROM issue_permissions g WHERE g.issue_id = i.id AND g.account_id = $1 AND g.permission = $4))
		ORDER BY i.id FOR UPDATE OF i`, u.AccountID, ids, access.EditIssues.Allows(u.Administrator, nil), string(access.EditIssues))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// setAll stores the values for all issues, which the caller has locked.
func setAll(ctx context.Context, tx pgx.Tx, ids []int64, values map[string]json.RawMessage, by string) error {
	var keys, texts []string
	for key, value := range values {
		keys, texts = append(keys, key), append(texts, string(value))
	}
	if _, err := tx.Exec(ctx, `INSERT INTO issue_properties (issue_id, key, value, set_by, set_at)
		SELECT i.id, v.key, v.value::jsonb, $4, clock_timestamp()
		FROM unnest($1::bigint[]) AS i(id), unnest($2::text[], $3::text[]) AS v(key, value)
		ON CONFLICT (issue_id, key) DO UPDATE SET value = excluded.value, set_by = excluded.set_by, set_at = excluded.set_at`,
		ids, keys, texts, by); err != nil {
		return stored(err)
	}
	var full bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM issue_properties WHERE issue_id = ANY($1) GROUP BY issue_id HAVING count(*) > $2)`,
		ids, maxKeys).Scan(&full); err != nil {
		return err
	}
	if full {
		return tooMany
	}
	return nil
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
		return setAll(ctx, tx, ids, values, u.AccountID)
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
		if values[item.IssueID] == nil {
			order = append(order, item.IssueID)
			values[item.IssueID] = found
		} else {
			maps.Copy(values[item.IssueID], found) // a repeated issue adds to what came before
		}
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
		for _, id := range ids {
			if err := setAll(ctx, tx, []int64{id}, values[id], u.AccountID); err != nil {
				return err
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
			WHERE p.issue_id = i.id AND p.key = $2 AND ` + access.VisibleIssue("i", "$1") + ` AND ` + access.Listed("i") + `
			AND ($3 OR EXISTS (SELECT 1 FROM project_permissions g WHERE g.project_id = i.project_id AND g.account_id = $1 AND g.permission = $4)
				OR EXISTS (SELECT 1 FROM issue_permissions g WHERE g.issue_id = i.id AND g.account_id = $1 AND g.permission = $4))
			AND (coalesce(cardinality($5::bigint[]), 0) = 0 OR i.id = ANY($5))`
		if hasValue {
			sql += ` AND p.value = $6::jsonb`
			args = append(args, string(in.CurrentValue))
		}
		_, err := tx.Exec(ctx, sql, args...)
		return stored(err)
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
		sql := `SELECT i.id FROM issues i WHERE ` + access.VisibleIssue("i", "$1") + ` AND ` + access.Listed("i") + `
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
		sql += " ORDER BY i.id FOR UPDATE OF i"
		rows, err := tx.Query(ctx, sql, args...)
		if err != nil {
			return stored(err)
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return stored(err)
		}
		return setAll(ctx, tx, ids, map[string]json.RawMessage{key: value}, u.AccountID)
	})
	if err != nil {
		return err
	}
	return s.replyTask(w, r, key)
}
