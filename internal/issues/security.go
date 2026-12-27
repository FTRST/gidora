package issues

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

const chooseLevel = "Choose a security level that lets you see this issue."

func setSecurity(i *issue, raw json.RawMessage) string {
	i.level, i.levelName, i.levelDescription = "", "", ""
	if isNull(raw) {
		return ""
	}
	var ref struct {
		ID json.RawMessage `json:"id"`
	}
	if json.Unmarshal(raw, &ref) != nil {
		return chooseLevel
	}
	if json.Unmarshal(ref.ID, &i.level) != nil {
		i.level = string(ref.ID)
	}
	if id, err := strconv.ParseInt(i.level, 10, 64); err != nil || id <= 0 {
		return chooseLevel
	}
	return ""
}

func (i issue) security(origin string) *api.SecurityLevel {
	if i.level == "" {
		return nil
	}
	return &api.SecurityLevel{Id: &i.level, Name: &i.levelName, Description: &i.levelDescription, Self: new(origin + "/rest/api/3/securitylevel/" + i.level)}
}

// Check the proposed row, including simultaneous changes to people and level.
func (i *issue) checkSecurity(ctx context.Context, tx pgx.Tx, viewer string, g access.Grants, before issue, in input) error {
	explicit := in.Fields["security"] != nil || len(in.Update["security"]) > 0
	if explicit && !g.Can(access.SetIssueSecurity) {
		return access.Forbidden
	}
	if before.id == 0 && !explicit || explicit && i.level != "" {
		err := tx.QueryRow(ctx, `SELECT l.id::text,l.name,l.description FROM security_levels l JOIN projects p ON p.security_scheme_id=l.scheme_id
			WHERE p.id=$1 AND p.id IN (SELECT visible_projects($2)) AND (l.id::text=$3 OR $3='' AND l.is_default)`, i.projectID, viewer, i.level).Scan(&i.level, &i.levelName, &i.levelDescription)
		if errors.Is(err, pgx.ErrNoRows) {
			if explicit {
				return httpapi.Invalid(map[string]string{"security": chooseLevel})
			}
			return nil
		}
		if err != nil {
			return err
		}
	}
	if i.level == "" {
		return nil
	}
	if explicit || before.id == 0 {
		ok, err := i.canSee(ctx, tx, viewer)
		if err != nil {
			return err
		}
		if !ok {
			return httpapi.Invalid(map[string]string{"security": chooseLevel})
		}
	}
	if i.assignee != nil && deref(before.assignee) != *i.assignee {
		ok, err := i.canSee(ctx, tx, *i.assignee)
		if err != nil {
			return err
		}
		if !ok {
			return httpapi.Invalid(map[string]string{"assignee": "Choose someone who can see this issue."})
		}
	}
	return nil
}

// inheritLevel gives a new sub-task the level of its parent, unless the request
// chooses one, so that it doesn't tell more people about the work.
func (i *issue) inheritLevel(ctx context.Context, tx pgx.Tx, viewer auth.User, in input) error {
	if !i.follows() || in.Fields["security"] != nil || len(in.Update["security"]) > 0 {
		return nil
	}
	parent, err := findNamed(ctx, tx, viewer, strconv.FormatInt(*i.parent, 10))
	i.level = parent.level
	return err
}

// canSee says whether the account could see the issue with the level and the people
// that it has here, saved or not.
func (i issue) canSee(ctx context.Context, tx pgx.Tx, account string) (ok bool, err error) {
	err = tx.QueryRow(ctx, `SELECT `+access.VisibleIssue("candidate", "$1")+` FROM
		(SELECT $2::bigint project_id,nullif($3::text,'')::bigint level_id,$4::text reporter_account_id,$5::text assignee_account_id) candidate`,
		account, i.projectID, i.level, i.reporter, i.assignee).Scan(&ok)
	return ok, err
}

func (s *Service) securityField(ctx context.Context, u auth.User, origin string, project, id int64, form []api.FieldCreateMetadata) ([]api.FieldCreateMetadata, error) {
	rows, err := s.DB.Query(ctx, `SELECT l.id::text,l.name,l.description,l.is_default,`+access.VisibleIssue("candidate", "$1")+`
		FROM projects p JOIN security_levels l ON l.scheme_id=p.security_scheme_id
		LEFT JOIN issues i ON i.id=$3 AND i.project_id=p.id AND `+access.VisibleIssue("i", "$1")+`
		CROSS JOIN LATERAL (SELECT p.id project_id,l.id level_id,coalesce(i.reporter_account_id,$1) reporter_account_id,i.assignee_account_id) candidate
		WHERE p.id=$2 AND p.id IN (SELECT visible_projects($1)) AND ($3=0 OR i.id IS NOT NULL)
		AND ($4 OR EXISTS (SELECT 1 FROM project_permissions g WHERE g.project_id=p.id AND g.account_id=$1 AND g.permission=$5)
		OR EXISTS (SELECT 1 FROM issue_permissions g WHERE g.issue_id=i.id AND g.account_id=$1 AND g.permission=$5))
		ORDER BY lower(l.name)`, u.AccountID, project, id, u.Administrator, access.SetIssueSecurity)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	allowed := []any{}
	key := "security"
	f := api.FieldCreateMetadata{
		Key: &key, FieldId: &key, Name: new("Security level"), Required: new(bool),
		Operations: &[]string{"set"}, AllowedValues: &allowed, HasDefaultValue: new(bool),
		Schema: &api.JsonTypeBean{Type: new("securitylevel"), System: &key},
	}
	found := false
	for rows.Next() {
		var i issue
		var def, ok bool
		if err := rows.Scan(&i.level, &i.levelName, &i.levelDescription, &def, &ok); err != nil {
			return nil, err
		}
		found = true
		if def && id == 0 {
			*f.HasDefaultValue = true
		}
		if ok {
			level := i.security(origin)
			allowed = append(allowed, level)
			if def && id == 0 {
				f.DefaultValue = level
			}
		}
	}
	if found {
		form = append(form, f)
	}
	return form, rows.Err()
}
