package schemes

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
	"github.com/occupysaas/gidora/internal/httpapi"
)

var badSecurity = httpapi.Fail(400, "Check the scheme, levels and members.")
var noLevel = httpapi.Fail(404, "The level or member was not found.")

func (s service) securityPage(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !u.Administrator {
		return adminsOnly
	}
	q := r.URL.Query()
	if strings.Contains(r.URL.RawQuery, "%00") || strings.ContainsRune(r.URL.Path, 0) {
		return badSecurity
	}
	start, size, err := httpapi.Page(q, 50, 100)
	if err != nil {
		return err
	}
	origin, ctx := s.auth.Origin(r), r.Context()
	var result any
	err = s.snapshot(ctx, func(tx pgx.Tx) error {
		var admin bool
		if err := tx.QueryRow(ctx, "SELECT active AND administrator FROM users WHERE account_id=$1", u.AccountID).Scan(&admin); err != nil {
			return err
		}
		if !admin {
			return adminsOnly
		}
		switch r.URL.Path {
		case securityPath + "/level":
			only, err := httpapi.Bool(q, "onlyDefault")
			if err != nil {
				return err
			}
			rows, err := tx.Query(ctx, `SELECT id::text,scheme_id::text,name,description,is_default FROM security_levels
		WHERE ($1::text[] IS NULL AND $2::text[] IS NULL OR id::text=ANY($1) OR scheme_id::text=ANY($2))
		AND (NOT $3 OR is_default) ORDER BY id`, q["id"], q["schemeId"], only)
			if err != nil {
				return err
			}
			all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (l api.SecurityLevel, err error) {
				err = row.Scan(&l.Id, &l.IssueSecuritySchemeId, &l.Name, &l.Description, &l.IsDefault)
				if err == nil {
					levelLink(origin, &l)
				}
				return l, err
			})
			if err != nil {
				return err
			}
			values := httpapi.Slice(all, start, size)
			total := int64(len(all))
			self, next, last := httpapi.PageLinks(r, origin, start, size, len(values), total)
			result = api.PageBeanSecurityLevel{Values: &values, Total: &total, StartAt: &start, MaxResults: &size, Self: self, NextPage: next, IsLast: last}
		case securityPath + "/project":
			rows, err := tx.Query(ctx, `SELECT id::text,security_scheme_id::text FROM projects WHERE id IN (SELECT visible_projects($1))
		AND security_scheme_id IS NOT NULL AND ($2::text[] IS NULL OR security_scheme_id::text=ANY($2))
		AND ($3::text[] IS NULL OR id::text=ANY($3)) ORDER BY id`, u.AccountID, q["issueSecuritySchemeId"], q["projectId"])
			if err != nil {
				return err
			}
			all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (m api.IssueSecuritySchemeToProjectMapping, err error) {
				return m, row.Scan(&m.ProjectId, &m.IssueSecuritySchemeId)
			})
			if err != nil {
				return err
			}
			values := httpapi.Slice(all, start, size)
			total := int64(len(all))
			self, next, last := httpapi.PageLinks(r, origin, start, size, len(values), total)
			result = api.PageBeanIssueSecuritySchemeToProjectMapping{Values: &values, Total: &total, StartAt: &start, MaxResults: &size, Self: self, NextPage: next, IsLast: last}
		case securityPath + "/search":
			rows, err := tx.Query(ctx, `SELECT s.id,s.name,s.description,l.id,ARRAY(SELECT p.id FROM projects p
		WHERE p.security_scheme_id=s.id AND p.id IN (SELECT visible_projects($1)) AND ($3::text[] IS NULL OR p.id::text=ANY($3)) ORDER BY p.id)
		FROM security_schemes s LEFT JOIN security_levels l ON l.scheme_id=s.id AND l.is_default
		WHERE ($2::text[] IS NULL OR s.id::text=ANY($2)) ORDER BY lower(s.name),s.id`, u.AccountID, q["id"], q["projectId"])
			if err != nil {
				return err
			}
			all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (v api.SecuritySchemeWithProjects, err error) {
				err = row.Scan(&v.Id, &v.Name, &v.Description, &v.DefaultLevel, &v.ProjectIds)
				if err == nil {
					v.Self = new(origin + securityPath + "/" + strconv.FormatInt(*v.Id, 10))
				}
				return v, err
			})
			if err != nil {
				return err
			}
			if q.Has("projectId") {
				all = slices.DeleteFunc(all, func(v api.SecuritySchemeWithProjects) bool { return len(*v.ProjectIds) == 0 })
			}
			values := httpapi.Slice(all, start, size)
			total := int64(len(all))
			self, next, last := httpapi.PageLinks(r, origin, start, size, len(values), total)
			result = api.PageBeanSecuritySchemeWithProjects{Values: &values, Total: &total, StartAt: &start, MaxResults: &size, Self: self, NextPage: next, IsLast: last}
		default:
			id := r.PathValue("issueSecuritySchemeId")
			var exists bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM security_schemes WHERE id::text=$1)", id).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return noSecurity
			}
			list, err := members(ctx, tx, u, []string{id}, q["issueSecurityLevelId"], nil)
			if err != nil {
				return err
			}
			all := make([]api.IssueSecurityLevelMember, len(list))
			for i, m := range list {
				all[i].Id, _ = strconv.ParseInt(*m.Id, 10, 64)
				all[i].IssueSecurityLevelId, _ = strconv.ParseInt(*m.IssueSecurityLevelId, 10, 64)
				all[i].Holder = *m.Holder
			}
			values := httpapi.Slice(all, start, size)
			total := int64(len(all))
			self, next, last := httpapi.PageLinks(r, origin, start, size, len(values), total)
			result = api.PageBeanIssueSecurityLevelMember{Values: &values, Total: &total, StartAt: &start, MaxResults: &size, Self: self, NextPage: next, IsLast: last}
		}
		return nil
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, result)
	return nil
}

func (s service) securityEdit(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !u.Administrator {
		return adminsOnly
	}
	if strings.ContainsRune(r.URL.Path, 0) || strings.Contains(r.URL.RawQuery, "%00") {
		return badSecurity
	}
	var raw json.RawMessage
	var err error
	if r.Method == "PUT" {
		raw, err = httpapi.Read[json.RawMessage](w, r)
		if err != nil {
			return err
		}
		if strings.Contains(string(raw), `\u0000`) {
			return badSecurity
		}
	}
	ctx := r.Context()
	err = s.write(ctx, u, func(tx pgx.Tx) error {
		switch r.URL.Path {
		case securityPath + "/level/default":
			return defaults(ctx, tx, raw)
		case securityPath + "/project":
			return associate(ctx, tx, u, raw)
		}
		id := pathID(r, "schemeId")
		if r.PathValue("id") != "" {
			id = pathID(r, "id")
		}
		version, err := lockSecurity(ctx, tx, id)
		if err != nil {
			return err
		}
		if r.URL.Query().Has("version") && r.URL.Query().Get("version") != strconv.FormatInt(version, 10) {
			return staleSecurity
		}
		var in api.UpdateIssueSecuritySchemeRequestBean
		if r.PathValue("id") != "" {
			if json.Unmarshal(raw, &in) != nil || in.Name == nil && in.Description == nil {
				return badSecurity
			}
			if in.Name != nil {
				if err := checkName(in.Name); err != nil {
					return err
				}
			}
		} else if err := editLevels(ctx, tx, u, r, id, raw); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE security_schemes SET version=version+1,name=coalesce($2,name),description=coalesce($3,description) WHERE id=$1`, id, in.Name, in.Description)
		return err
	})
	if err != nil {
		var problem *httpapi.Error
		if errors.As(err, &problem) && problem.Fields["trash"] != "" {
			return httpapi.Fail(409, "A project in the trash uses this level.")
		}
		return securityError(err)
	}
	w.WriteHeader(204)
	return nil
}

func defaults(ctx context.Context, tx pgx.Tx, raw json.RawMessage) error {
	var in api.SetDefaultLevelsRequest
	// An omitted ID must never clear a choice.
	var required struct {
		DefaultValues []map[string]json.RawMessage
	}
	if json.Unmarshal(raw, &in) != nil || json.Unmarshal(raw, &required) != nil || in.DefaultValues == nil ||
		len(*in.DefaultValues) != len(required.DefaultValues) || len(required.DefaultValues) == 0 || len(required.DefaultValues) > 1000 {
		return badSecurity
	}
	changes := map[int64]*string{}
	var ids []int64
	for i, v := range *in.DefaultValues {
		id, err := strconv.ParseInt(text(v.IssueSecuritySchemeId), 10, 64)
		if _, seen := changes[id]; err != nil || seen || len(required.DefaultValues[i]["defaultLevelId"]) == 0 {
			return badSecurity
		}
		changes[id] = v.DefaultLevelId
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		if _, err := lockSecurity(ctx, tx, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE security_levels SET is_default=false WHERE scheme_id=$1 AND is_default", id); err != nil {
			return err
		}
		if level := changes[id]; level != nil {
			done, err := tx.Exec(ctx, "UPDATE security_levels SET is_default=true WHERE scheme_id=$1 AND id::text=$2", id, level)
			if err != nil {
				return err
			}
			if done.RowsAffected() == 0 {
				return badSecurity
			}
		}
		if _, err := tx.Exec(ctx, "UPDATE security_schemes SET version=version+1 WHERE id=$1", id); err != nil {
			return err
		}
	}
	return nil
}

func associate(ctx context.Context, tx pgx.Tx, u auth.User, raw json.RawMessage) error {
	var in api.AssociateSecuritySchemeWithProjectDetails
	// An omitted ID must never clear a choice.
	var required struct {
		SchemeId                      json.RawMessage
		OldToNewSecurityLevelMappings []struct{ NewLevelId json.RawMessage }
	}
	if json.Unmarshal(raw, &in) != nil || json.Unmarshal(raw, &required) != nil || len(required.SchemeId) == 0 {
		return badSecurity
	}
	project, err := strconv.ParseInt(text(in.ProjectId), 10, 64)
	if err != nil || project <= 0 {
		return badSecurity
	}
	var target, old, version int64
	if in.SchemeId != nil {
		target, err = strconv.ParseInt(*in.SchemeId, 10, 64)
		if err != nil || target <= 0 {
			return badSecurity
		}
	}
	err = tx.QueryRow(ctx, `SELECT coalesce(security_scheme_id,0) FROM projects WHERE id=$1 AND id IN (SELECT visible_projects($2)) FOR UPDATE`, project, u.AccountID).Scan(&old)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpapi.Fail(404, "The project was not found.")
	}
	if err != nil {
		return err
	}
	if old != 0 {
		if err := tx.QueryRow(ctx, "SELECT version FROM security_schemes WHERE id=$1", old).Scan(&version); err != nil {
			return err
		}
	}
	mapping := map[string]string{}
	if in.OldToNewSecurityLevelMappings != nil {
		if len(*in.OldToNewSecurityLevelMappings) != len(required.OldToNewSecurityLevelMappings) {
			return badSecurity
		}
		for i, m := range *in.OldToNewSecurityLevelMappings {
			from := text(m.OldLevelId)
			if from == "" || mapping[from] != "" || len(required.OldToNewSecurityLevelMappings[i].NewLevelId) == 0 || old == target {
				return badSecurity
			}
			to := "none"
			if m.NewLevelId != nil {
				to = *m.NewLevelId
				if to == "" || to == "none" {
					return badSecurity
				}
			}
			mapping[from] = to
		}
	}
	return switchSecurity(ctx, tx, u, project, api.IssueSecurityChange{Previous: &old, Version: version, SchemeId: target, Mapping: &mapping})
}

func editLevels(ctx context.Context, tx pgx.Tx, u auth.User, r *http.Request, id int64, raw json.RawMessage) error {
	rows, err := tx.Query(ctx, "SELECT id::text FROM security_levels WHERE scheme_id=$1 ORDER BY id", id)
	if err != nil {
		return err
	}
	levels, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (l api.LevelChange, err error) { return l, row.Scan(&l.Id) })
	if err != nil {
		return err
	}
	level := r.PathValue("levelId")
	at := slices.IndexFunc(levels, func(l api.LevelChange) bool { return *l.Id == level })
	if level != "" && at < 0 {
		return noLevel
	}
	mapping := map[string]string{}
	switch {
	case level == "":
		var in api.AddSecuritySchemeLevelsRequestBean
		if json.Unmarshal(raw, &in) != nil || in.Levels == nil || len(*in.Levels) == 0 {
			return badSecurity
		}
		levels = append(levels, newLevels(in.Levels)...)
	case r.PathValue("memberId") != "":
		done, err := tx.Exec(ctx, "DELETE FROM security_members WHERE id::text=$1 AND level_id::text=$2", r.PathValue("memberId"), level)
		if err != nil {
			return err
		}
		if done.RowsAffected() == 0 {
			return noLevel
		}
		return nil
	case strings.HasSuffix(r.URL.Path, "/member"):
		var in api.SecuritySchemeMembersRequest
		if json.Unmarshal(raw, &in) != nil || in.Members == nil || len(*in.Members) == 0 {
			return badSecurity
		}
		var grants []api.PermissionGrant
		for _, m := range *in.Members {
			if text(m.Type) == "userCustomField" {
				return badSecurity
			}
			grants = append(grants, api.PermissionGrant{Permission: new(string(access.SetIssueSecurity)), Holder: &api.PermissionHolder{Type: text(m.Type), Parameter: m.Parameter}})
		}
		holders, err := resolve(ctx, tx, grants)
		if err != nil {
			return err
		}
		for _, m := range holders {
			if err := insertMember(ctx, tx, level, m); err != nil {
				return err
			}
		}
		return nil
	case r.Method == "DELETE":
		levels = slices.Delete(levels, at, at+1)
		if r.URL.Query().Has("replaceWith") {
			to := r.URL.Query().Get("replaceWith")
			if !slices.ContainsFunc(levels, func(l api.LevelChange) bool { return *l.Id == to }) {
				return badSecurity
			}
			mapping[level] = to
		}
	default:
		var in api.UpdateIssueSecurityLevelDetails
		if json.Unmarshal(raw, &in) != nil || in.Name == nil && in.Description == nil {
			return badSecurity
		}
		levels[at].Name, levels[at].Description = in.Name, in.Description
	}
	return saveLevels(ctx, tx, u, id, levels, &mapping)
}
