package fields

import (
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/metadata"
)

type listField struct {
	key       string
	types     []int
	base      api.FieldAssociationParameters
	overrides []api.WorkTypeParameters
}

// A negative ID is the effective list of a project with local contexts.
func (a association) entries() ([]listField, error) {
	out := []listField{}
	for _, s := range a.system {
		k := *s.Id
		out = append(out, listField{key: k, overrides: []api.WorkTypeParameters{}, base: api.FieldAssociationParameters{IsRequired: k == "summary" || k == "project" || k == "issuetype"}})
	}
	rows, err := a.tx.Query(a, `WITH scope AS (
  SELECT field_id,type_ids FROM field_scopes WHERE scheme_id=$1
  UNION ALL
  SELECT f.id,s.type_ids FROM custom_fields f CROSS JOIN LATERAL field_scope(f.id,-$1::bigint) s
  WHERE $1<0 AND -$1 IN (SELECT visible_projects($2)))
 SELECT 'customfield_'||f.id,s.type_ids,coalesce(b.required,false),coalesce(b.description,f.description),
  coalesce((SELECT jsonb_agg(jsonb_build_object('workTypeId',o.type_id,'isRequired',coalesce(o.required,b.required,false),
   'description',coalesce(o.description,b.description,f.description)) ORDER BY o.type_id)
   FROM field_parameters o WHERE o.scheme_id=greatest($1,1) AND o.field_id=f.id AND o.type_id IS NOT NULL
    AND (o.required IS NOT NULL OR o.description IS NOT NULL) AND (s.type_ids='{}' OR o.type_id=ANY(s.type_ids))),'[]')
 FROM scope s JOIN custom_fields f ON f.id=s.field_id LEFT JOIN field_parameters b
 ON b.field_id=f.id AND b.scheme_id=greatest($1,1) AND b.type_id IS NULL
 WHERE NOT f.trashed ORDER BY f.id`, a.id, a.viewer)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var f listField
		if err = rows.Scan(&f.key, &f.types, &f.base.IsRequired, &f.base.Description, &f.overrides); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (a association) fields() (any, error) {
	all, err := a.entries()
	if err != nil {
		return nil, err
	}
	key := a.r.PathValue("fieldId")
	out := []any{}
	for _, f := range all {
		if key != "" {
			if key == f.key {
				return api.GetFieldAssociationParametersResponse{FieldId: key, Parameters: &f.base, WorkTypeParameters: &f.overrides}, nil
			}
			continue
		}
		if !includes(a.r.URL.Query(), "fieldId", f.key) {
			continue
		}
		types := []string{}
		for _, id := range f.types {
			types = append(types, strconv.Itoa(id))
		}
		overrides := []api.SearchResultWorkTypeParameters{}
		for _, p := range f.overrides {
			overrides = append(overrides, api.SearchResultWorkTypeParameters{WorkTypeId: new(number(p.WorkTypeId)), Description: p.Description, IsRequired: &p.IsRequired})
		}
		out = append(out, api.FieldAssociationSchemeFieldSearchResult{FieldId: &f.key, RestrictedToWorkTypes: &types,
			Parameters: &api.SearchResultFieldParameters{IsRequired: &f.base.IsRequired, Description: f.base.Description}, WorkTypeParameters: &overrides})
	}
	if key != "" {
		return nil, missingList
	}
	return out, nil
}

func (a association) projectFields() (any, error) {
	q := a.r.URL.Query()
	if !q.Has("projectId") || !q.Has("workTypeId") || q.Get("maxResults") == "0" {
		return nil, badList
	}
	rows, err := a.tx.Query(a, `SELECT project_id,scheme_id FROM project_field_lists($1)
  WHERE project_id::text=ANY($2) ORDER BY project_id`, a.viewer, q["projectId"])
	if err != nil {
		return nil, err
	}
	projects, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct{ Project, Scheme int64 }])
	if err != nil {
		return nil, err
	}
	if len(projects) != len(q["projectId"]) {
		return nil, missingList
	}
	ids := []int64{}
	for _, p := range projects {
		ids = append(ids, p.Project)
	}
	types, err := metadata.ProjectTypes(a, a.tx, a.viewer, ids...)
	if err != nil {
		return nil, err
	}
	cache := map[int64][]listField{}
	out := []any{}
	for _, p := range projects {
		a.id = p.Scheme
		if cache[a.id] == nil {
			cache[a.id], err = a.entries()
			if err != nil {
				return nil, err
			}
		}
		for _, t := range types[p.Project] {
			if !includes(q, "workTypeId", strconv.Itoa(t.ID)) {
				continue
			}
			for _, f := range cache[a.id] {
				if !includes(q, "fieldId", f.key) || len(f.types) > 0 && !slices.Contains(f.types, t.ID) {
					continue
				}
				required, desc := f.base.IsRequired, f.base.Description
				if f.key == "parent" {
					required = t.Level == metadata.SubtaskLevel
				}
				for _, v := range f.overrides {
					if v.WorkTypeId == int64(t.ID) {
						required, desc = v.IsRequired, v.Description
					}
				}
				out = append(out, api.ProjectFieldBean{ProjectId: &p.Project, WorkTypeId: new(int64(t.ID)), FieldId: &f.key, IsRequired: &required, Description: desc})
			}
		}
	}
	return out, nil
}
