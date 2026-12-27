package fields

import (
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/httpapi"
)

// The published examples use scalar identifiers despite the object schema.
type directAssociations struct {
	AssociationContexts []struct {
		Type       string
		Identifier int64
	}
	Fields []struct{ Type, Identifier string }
}

func (a association) projects() error {
	assignments := map[int64]int64{}
	var ids []int64
	var keys []string
	if a.op == "associateProjectsToFieldAssociationSchemes" {
		b, err := httpapi.Read[api.AssociateProjectsToFieldAssociationSchemesJSONBody](a.w, a.r)
		if err != nil {
			return err
		}
		for key, item := range b {
			scheme, err := strconv.ParseInt(key, 10, 64)
			if err != nil || scheme < 1 || len(item.ProjectIds) == 0 {
				return badList
			}
			for _, p := range item.ProjectIds {
				if assignments[p] != 0 {
					return badList
				}
				assignments[p] = scheme
				ids = append(ids, p)
			}
		}
	} else {
		b, err := httpapi.Read[directAssociations](a.w, a.r)
		if err != nil {
			return err
		}
		if len(b.Fields) == 0 || len(b.Fields) > 50 || len(b.AssociationContexts) > 100 {
			return badList
		}
		for _, f := range b.Fields {
			if f.Type != "FIELD_ID" || slices.Contains(keys, f.Identifier) {
				return badList
			}
			keys = append(keys, f.Identifier)
		}
		for _, p := range b.AssociationContexts {
			if p.Type != "PROJECT_ID" || slices.Contains(ids, p.Identifier) {
				return badList
			}
			ids = append(ids, p.Identifier)
		}
	}
	if len(ids) == 0 {
		return badList
	}
	slices.Sort(ids)
	rows, err := a.tx.Query(a, "SELECT id FROM projects WHERE id=ANY($1) AND id IN (SELECT visible_projects($2)) ORDER BY id FOR UPDATE", ids, a.viewer)
	if err != nil {
		return err
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	if !slices.Equal(ids, found) {
		return missingList
	}
	for _, p := range ids {
		if _, err = access.Require(a, a.tx, a.viewer, p, access.AdministerProjects); err != nil {
			return err
		}
	}
	if err = a.lock(); err != nil {
		return err
	}
	var schemes []int64
	for _, p := range ids {
		var old int64
		if err = a.tx.QueryRow(a, "SELECT scheme_id FROM project_field_lists($1) WHERE project_id=$2", a.viewer, p).Scan(&old); err != nil {
			return err
		}
		if old < 0 {
			return sharedContext
		}
		if len(keys) > 0 {
			if !slices.Contains(schemes, old) {
				schemes = append(schemes, old)
			}
			continue
		}
		a.id = assignments[p]
		if err = a.checkList(); err != nil {
			return err
		}
		if a.id == 1 {
			_, err = a.tx.Exec(a, "DELETE FROM field_scheme_projects WHERE project_id=$1 AND project_id IN (SELECT visible_projects($2))", p, a.viewer)
		} else {
			_, err = a.tx.Exec(a, `INSERT INTO field_scheme_projects(project_id,scheme_id)
    SELECT id,$2 FROM projects WHERE id=$1 AND id IN (SELECT visible_projects($3))
    ON CONFLICT(project_id) DO UPDATE SET scheme_id=excluded.scheme_id`, p, a.id, a.viewer)
		}
		if err != nil {
			return err
		}
	}
	for _, key := range keys {
		for _, scheme := range schemes {
			a.id = scheme
			if err = a.setItem(key, []int64{}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (a association) items() error {
	var batch api.UpdateFieldsAssociatedWithSchemesJSONBody
	if a.r.Method == "DELETE" {
		b, err := httpapi.Read[api.RemoveFieldsAssociatedWithSchemesJSONBody](a.w, a.r)
		if err != nil {
			return err
		}
		batch = api.UpdateFieldsAssociatedWithSchemesJSONBody{}
		for key, v := range b {
			batch[key] = []api.UpdateFieldAssociationsRequestItem{{SchemeIds: v.SchemeIds}}
		}
	} else {
		var err error
		batch, err = httpapi.Read[api.UpdateFieldsAssociatedWithSchemesJSONBody](a.w, a.r)
		if err != nil {
			return err
		}
	}
	if len(batch) == 0 || len(batch) > 100 {
		return badList
	}
	for key, items := range batch {
		if len(items) == 0 {
			return badList
		}
		seen := map[int64]bool{}
		for _, item := range items {
			if len(item.SchemeIds) == 0 || len(item.SchemeIds) > 50 {
				return badList
			}
			types := deref(item.RestrictedToWorkTypes)
			var count int
			if err := a.tx.QueryRow(a, "SELECT count(*) FROM issue_types WHERE id::bigint=ANY($1::bigint[])", types).Scan(&count); err != nil {
				return err
			}
			if count != len(types) {
				return badList
			}
			for _, id := range item.SchemeIds {
				if seen[id] {
					return badList
				}
				seen[id] = true
				a.id = id
				if err := a.setItem(key, types); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (a association) fieldID(key string) (int64, error) {
	if !strings.HasPrefix(key, "customfield_") || strings.ContainsRune(key, 0) {
		return 0, httpapi.Fail(400, "Only custom fields can change.")
	}
	if a.id < 0 {
		return 0, sharedContext
	}
	if err := a.checkList(); err != nil {
		return 0, err
	}
	var id int64
	err := a.tx.QueryRow(a, "SELECT id FROM custom_fields WHERE NOT trashed AND 'customfield_'||id=$1", key).Scan(&id)
	return id, err
}

func (a association) setItem(key string, types []int64) error {
	f, err := a.fieldID(key)
	if err != nil {
		return err
	}
	if a.r.Method == "DELETE" {
		if a.id == 1 {
			_, err = a.tx.Exec(a, "UPDATE field_contexts SET all_projects=false,detached=true WHERE field_id=$1 AND all_projects", f)
		} else {
			_, err = a.tx.Exec(a, "DELETE FROM field_scheme_items WHERE scheme_id=$1 AND field_id=$2", a.id, f)
		}
		if err != nil {
			return err
		}
		_, err = a.tx.Exec(a, "DELETE FROM field_parameters WHERE scheme_id=$1 AND field_id=$2", a.id, f)
		return err
	}
	// Never share the options of a project-specific context.
	var c int64
	err = a.tx.QueryRow(a, "SELECT id FROM field_contexts WHERE field_id=$1 AND (all_projects OR detached) ORDER BY all_projects DESC LIMIT 1", f).Scan(&c)
	if err == pgx.ErrNoRows {
		return sharedContext
	}
	if err != nil {
		return err
	}
	if a.id == 1 {
		_, err = a.tx.Exec(a, "UPDATE field_contexts SET all_projects=true,detached=false,type_ids=$2 WHERE id=$1", c, types)
	} else {
		_, err = a.tx.Exec(a, `INSERT INTO field_scheme_items(scheme_id,field_id,context_id,type_ids) VALUES($1,$2,$3,$4)
    ON CONFLICT(scheme_id,field_id) DO UPDATE SET type_ids=excluded.type_ids`, a.id, f, c, types)
	}
	return err
}

func (a association) parameters() error {
	if a.r.Method == "DELETE" {
		b, err := httpapi.Read[api.RemoveFieldAssociationSchemeItemParametersJSONBody](a.w, a.r)
		if err != nil {
			return err
		}
		count := 0
		for key, items := range b {
			if len(items) == 0 {
				return badList
			}
			for _, v := range items {
				names, types := deref(v.Parameters), deref(v.WorkTypeIds)
				count += len(names) * len(types)
				if count > 100 || len(types) == 0 || len(names) == 0 || v.SchemeId == nil {
					return badList
				}
				for _, name := range names {
					if name != "description" && name != "isRequired" {
						return badList
					}
				}
				a.id = *v.SchemeId
				f, err := a.fieldID(key)
				if err != nil {
					return err
				}
				_, err = a.tx.Exec(a, `UPDATE field_parameters SET required=CASE WHEN $4 THEN NULL ELSE required END,
     description=CASE WHEN $5 THEN NULL ELSE description END WHERE scheme_id=$1 AND field_id=$2 AND type_id::bigint=ANY($3::bigint[])`, a.id, f, types, slices.Contains(names, "isRequired"), slices.Contains(names, "description"))
				if err != nil {
					return err
				}
			}
		}
		if count == 0 {
			return badList
		}
		return nil
	}
	b, err := httpapi.Read[api.UpdateFieldAssociationSchemeItemParametersJSONBody](a.w, a.r)
	if err != nil {
		return err
	}
	if len(b) == 0 || len(b) > 100 {
		return badList
	}
	for key, items := range b {
		if len(items) == 0 || len(items) > 50 {
			return badList
		}
		for _, v := range items {
			ids := deref(v.SchemeIds)
			if len(ids) == 0 || len(ids) > 50 || v.Parameters == nil && len(deref(v.WorkTypeParameters)) == 0 {
				return badList
			}
			for _, id := range ids {
				a.id = id
				f, err := a.fieldID(key)
				if err != nil {
					return err
				}
				var types []int
				if err = a.tx.QueryRow(a, "SELECT type_ids FROM field_scopes WHERE scheme_id=$1 AND field_id=$2", id, f).Scan(&types); err != nil {
					return err
				}
				if p := v.Parameters; p != nil {
					if p.RendererType != nil {
						return badList
					}
					if err = a.setParameter(f, nil, p.IsRequired, p.Description); err != nil {
						return err
					}
				}
				for _, p := range deref(v.WorkTypeParameters) {
					if p.RendererType != nil || p.WorkTypeId == nil || *p.WorkTypeId < 1 || *p.WorkTypeId > 2147483647 || len(types) > 0 && !slices.Contains(types, int(*p.WorkTypeId)) {
						return badList
					}
					if err = a.setParameter(f, p.WorkTypeId, p.IsRequired, p.Description); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

func (a association) setParameter(f int64, kind *int64, required *bool, description *string) error {
	if required == nil && description == nil || description != nil && strings.ContainsRune(*description, 0) {
		return badList
	}
	_, err := a.tx.Exec(a, `INSERT INTO field_parameters(scheme_id,field_id,type_id,required,description)
  VALUES($1,$2,$3,$4,$5) ON CONFLICT(scheme_id,field_id,type_id) DO UPDATE SET
  required=coalesce(excluded.required,field_parameters.required),description=coalesce(excluded.description,field_parameters.description)`, a.id, f, kind, required, description)
	return err
}
