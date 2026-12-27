package schemes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
)

func securityError(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		if pg.ConstraintName == "security_scheme_name" {
			return httpapi.Invalid(map[string]string{"name": "Choose another scheme name."})
		}
		return httpapi.Invalid(map[string]string{"levels": "Choose distinct members and one default."})
	}
	return err
}

func checkName(name *string) error {
	if name != nil {
		*name = strings.TrimSpace(*name)
		if *name != "" && utf8.RuneCountInString(*name) <= 80 {
			return nil
		}
	}
	return httpapi.Invalid(map[string]string{"name": "Enter a name of up to 80 characters."})
}

func (s service) createSecurity(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[api.CreateIssueSecuritySchemeDetails](w, r)
	if err != nil {
		return err
	}
	if !u.Administrator {
		return adminsOnly
	}
	if err := checkName(in.Name); err != nil {
		return err
	}
	levels := newLevels(in.Levels)
	ctx := r.Context()
	var id int64
	err = s.write(ctx, u, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "INSERT INTO security_schemes(name,description) VALUES ($1,$2) RETURNING id", in.Name, text(in.Description)).Scan(&id); err != nil {
			return err
		}
		return saveLevels(ctx, tx, u, id, levels, nil)
	})
	if err != nil {
		return securityError(err)
	}
	httpapi.JSON(w, 201, api.SecuritySchemeId{Id: new(strconv.FormatInt(id, 10))})
	return nil
}

func lockSecurity(ctx context.Context, tx pgx.Tx, id int64) (int64, error) {
	var version int64
	err := tx.QueryRow(ctx, "SELECT version FROM security_schemes WHERE id=$1 FOR UPDATE", id).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, noSecurity
	}
	return version, err
}

func (s service) deleteSecurity(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, ctx := pathID(r, "id"), r.Context()
	err := s.write(ctx, u, func(tx pgx.Tx) error {
		if _, err := lockSecurity(ctx, tx, id); err != nil {
			return err
		}
		if err := access.InTrash(ctx, tx, "p.security_scheme_id = $1", id); err != nil {
			return err
		}
		done, err := tx.Exec(ctx, `DELETE FROM security_schemes WHERE id=$1 AND NOT EXISTS
			(SELECT 1 FROM projects WHERE security_scheme_id=$1 AND id IN (SELECT visible_projects($2)))`, id, u.AccountID)
		if err == nil && done.RowsAffected() == 0 {
			return httpapi.Fail(409, "Choose another scheme for the projects using this one.")
		}
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

func (s service) saveSecurity(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !u.Administrator {
		return adminsOnly
	}
	raw, err := httpapi.Read[json.RawMessage](w, r)
	if err != nil {
		return err
	}
	var in api.IssueSecurityChange
	// Both zeroes are meaningful when assigning the first scheme.
	var required struct{ SchemeID, Version *int64 }
	if json.Unmarshal(raw, &in) != nil || json.Unmarshal(raw, &required) != nil || required.SchemeID == nil || required.Version == nil {
		return httpapi.Fail(400, "Send a scheme ID and version.")
	}
	ctx := r.Context()
	var project int64
	if in.Project != nil {
		p, err := s.projects.Find(ctx, u, strings.ToUpper(*in.Project))
		if err != nil {
			return err
		}
		project = p.ID
	}
	err = s.write(ctx, u, func(tx pgx.Tx) error {
		if project != 0 {
			return switchSecurity(ctx, tx, u, project, in)
		}
		version, err := lockSecurity(ctx, tx, in.SchemeId)
		if err != nil {
			return err
		}
		if version != in.Version {
			return staleSecurity
		}
		if in.Name != nil {
			if err := checkName(in.Name); err != nil {
				return err
			}
		}
		if in.Levels != nil {
			if err := saveLevels(ctx, tx, u, in.SchemeId, *in.Levels, in.Mapping); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `UPDATE security_schemes SET name=coalesce($2,name),description=coalesce($3,description),
			version=version+1 WHERE id=$1`, in.SchemeId, in.Name, in.Description)
		return err
	})
	if err != nil {
		return securityError(err)
	}
	w.WriteHeader(204)
	return nil
}

func switchSecurity(ctx context.Context, tx pgx.Tx, u auth.User, project int64, in api.IssueSecurityChange) error {
	if in.Previous == nil || in.Levels != nil || in.Name != nil || in.Description != nil {
		return httpapi.Fail(400, "Send the previous scheme and the level mapping.")
	}
	// write already holds the server administrator's account. No role or
	// group can change that authority.
	var old int64
	var archived bool
	err := tx.QueryRow(ctx, `SELECT coalesce(security_scheme_id,0),archived_at IS NOT NULL FROM projects
		WHERE id=$1 AND id IN (SELECT visible_projects($2)) FOR UPDATE`, project, u.AccountID).Scan(&old, &archived)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpapi.Fail(404, "The project was not found.")
	}
	if err != nil {
		return err
	}
	if archived {
		return httpapi.Archived
	}
	if old != *in.Previous {
		return staleSecurity
	}
	rows, err := tx.Query(ctx, `SELECT id,version FROM security_schemes
		WHERE id IN ($1,$2) ORDER BY id FOR SHARE`, old, in.SchemeId)
	if err != nil {
		return err
	}
	versions := map[int64]int64{}
	var id, version int64
	if _, err := pgx.ForEachRow(rows, []any{&id, &version}, func() error {
		versions[id] = version
		return nil
	}); err != nil {
		return err
	}
	if in.SchemeId != 0 && versions[in.SchemeId] == 0 {
		return noSecurity
	}
	if versions[old] != in.Version || in.TargetVersion != nil && versions[in.SchemeId] != *in.TargetVersion {
		return staleSecurity
	}
	if old == in.SchemeId {
		return nil
	}
	if in.Mapping != nil {
		var sources, targets []string
		for from, to := range *in.Mapping {
			sources = append(sources, from)
			if to != "none" {
				targets = append(targets, to)
			}
		}
		var valid bool
		err := tx.QueryRow(ctx, `SELECT coalesce($2::text[],'{}') <@ ARRAY(SELECT id::text FROM security_levels WHERE scheme_id=$1)
		AND coalesce($4::text[],'{}') <@ ARRAY(SELECT id::text FROM security_levels WHERE scheme_id=$3)`, old, sources, in.SchemeId, targets).Scan(&valid)
		if err != nil {
			return err
		}
		if !valid {
			return badSecurity
		}
	}
	if err := remap(ctx, tx, u, project, old, in.SchemeId, nil, in.Mapping); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE projects SET security_scheme_id=nullif($2::bigint,0) WHERE id=$1 AND id IN (SELECT visible_projects($3))`, project, in.SchemeId, u.AccountID)
	return err
}

func saveLevels(ctx context.Context, tx pgx.Tx, u auth.User, scheme int64, levels []api.LevelChange, mapping *map[string]string) error {
	invalid := httpapi.Invalid(map[string]string{"levels": "Choose distinct level names and one default."})
	var grants []api.PermissionGrant
	for _, l := range levels {
		if l.Members != nil {
			for _, m := range *l.Members {
				if m.Type == "userCustomField" {
					return httpapi.Invalid(map[string]string{"levels": "A field cannot grant access to a security level."})
				}
				grants = append(grants, api.PermissionGrant{Permission: new(string(access.SetIssueSecurity)), Holder: &m})
			}
		}
	}
	holders, err := resolve(ctx, tx, grants)
	if err != nil {
		return err
	}
	var def string
	err = tx.QueryRow(ctx, "SELECT id::text FROM security_levels WHERE scheme_id=$1 AND is_default", scheme).Scan(&def)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE security_levels SET is_default=false WHERE scheme_id=$1 AND is_default", scheme); err != nil {
		return err
	}
	keep := []string{}
	names, seen := map[string]bool{}, map[string]bool{}
	for _, l := range levels {
		id := text(l.Id)
		if l.Name != nil || l.Id == nil {
			if checkName(l.Name) != nil {
				return invalid
			}
		}
		if l.Id == nil {
			err = tx.QueryRow(ctx, "INSERT INTO security_levels(scheme_id,name) VALUES ($1,$2) RETURNING id::text", scheme, l.Name).Scan(&id)
			if err != nil {
				return err
			}
		}
		var name string
		isDefault := id == def
		if l.IsDefault != nil {
			isDefault = *l.IsDefault
		}
		err = tx.QueryRow(ctx, `UPDATE security_levels SET name=coalesce($3,name),description=coalesce($4,description),is_default=$5
			WHERE scheme_id=$1 AND id::text=$2 RETURNING lower(name)`, scheme, id, l.Name, l.Description, isDefault).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return invalid
		}
		if err != nil {
			return err
		}
		if names[name] || seen[id] {
			return invalid
		}
		names[name], seen[id] = true, true
		keep = append(keep, id)
		if l.Members == nil {
			continue
		}
		if _, err := tx.Exec(ctx, "DELETE FROM security_members WHERE level_id::text=$1", id); err != nil {
			return err
		}
		for range *l.Members {
			m := holders[0]
			holders = holders[1:]
			if err := insertMember(ctx, tx, id, m); err != nil {
				return err
			}
		}
	}
	if def != "" && !seen[def] {
		return httpapi.Fail(409, "Change the default before removing this level.")
	}
	if err := remap(ctx, tx, u, 0, scheme, scheme, keep, mapping); err != nil {
		return err
	}
	// Without their level, everyone in the project could see these issues.
	if err := access.InTrash(ctx, tx, `EXISTS (SELECT 1 FROM issues i JOIN security_levels l ON l.id = i.level_id
		WHERE i.project_id = p.id AND l.scheme_id = $1 AND NOT (l.id::text = ANY($2)))`, scheme, keep); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "DELETE FROM security_levels WHERE scheme_id=$1 AND NOT (id::text=ANY($2))", scheme, keep)
	return err
}

// A missing decision must never mean opening an issue to the whole project.
func remap(ctx context.Context, tx pgx.Tx, u auth.User, project, old, target int64, keep []string, mapping *map[string]string) error {
	rows, err := tx.Query(ctx, `SELECT id,name,array_agg(issue) FROM (SELECT l.id::text AS id,l.name,i.id AS issue FROM issues i JOIN security_levels l ON l.id=i.level_id
		WHERE `+access.VisibleIssue("i", "$1")+` AND ($2::bigint=0 OR i.project_id=$2) AND l.scheme_id=$3
		AND NOT (l.id::text=ANY(coalesce($4::text[],'{}'))) ORDER BY i.id FOR UPDATE OF i) locked GROUP BY id,name`, u.AccountID, project, old, keep)
	if err != nil {
		return err
	}
	type affected struct {
		ID, Name string
		IDs      []int64
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[affected])
	if err != nil {
		return err
	}
	if err := access.Upkeep(ctx, tx); err != nil {
		return err
	}
	for _, a := range all {
		if mapping == nil || (*mapping)[a.ID] == "" {
			return httpapi.Fail(409, fmt.Sprintf("Choose a replacement for %d issues at level %s.", len(a.IDs), a.ID))
		}
		change := issues.Change{Field: "security", From: a.ID, FromText: a.Name}
		if to := (*mapping)[a.ID]; to != "none" {
			err = tx.QueryRow(ctx, `SELECT id::text,name FROM security_levels WHERE scheme_id=$1 AND id::text=$2 AND ($3::text[] IS NULL OR id::text=ANY($3))`, target, to, keep).Scan(&change.To, &change.ToText)
			if errors.Is(err, pgx.ErrNoRows) {
				return httpapi.Invalid(map[string]string{"mapping": "Choose a level in the new scheme or none."})
			}
			if err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE issues i SET level_id=nullif($2::text,'')::bigint,updated_at=clock_timestamp()
			WHERE i.id=ANY($1) AND `+access.VisibleIssue("i", "$3"), a.IDs, change.To, u.AccountID); err != nil {
			return err
		}
		if _, err := issues.RecordAll(ctx, tx, a.IDs, u, change); err != nil {
			return err
		}
	}
	return nil
}

func newLevels(input *[]api.SecuritySchemeLevelBean) []api.LevelChange {
	var levels []api.LevelChange
	if input != nil {
		for _, l := range *input {
			holders := []api.PermissionHolder{}
			if l.Members != nil {
				for _, m := range *l.Members {
					holders = append(holders, api.PermissionHolder{Type: text(m.Type), Parameter: m.Parameter})
				}
			}
			levels = append(levels, api.LevelChange{Name: l.Name, Description: l.Description, IsDefault: l.IsDefault, Members: &holders})
		}
	}
	return levels
}

func insertMember(ctx context.Context, tx pgx.Tx, id string, m row) error {
	_, err := tx.Exec(ctx, `INSERT INTO security_members(level_id,holder,role_id,group_id,account_id)
				VALUES ($1::text::bigint,$2,nullif($3::bigint,0),nullif($4::text,'')::uuid,nullif($5::text,''))`, id, m.kind, m.role, m.group, m.account)
	return err
}
