package fields

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

var associationRoutes = map[string]string{
	"GET /rest/api/3/config/fieldschemes":                                  "getFieldAssociationSchemes",
	"POST /rest/api/3/config/fieldschemes":                                 "createFieldAssociationScheme",
	"DELETE /rest/api/3/config/fieldschemes/fields":                        "removeFieldsAssociatedWithSchemes",
	"PUT /rest/api/3/config/fieldschemes/fields":                           "updateFieldsAssociatedWithSchemes",
	"DELETE /rest/api/3/config/fieldschemes/fields/parameters":             "removeFieldAssociationSchemeItemParameters",
	"PUT /rest/api/3/config/fieldschemes/fields/parameters":                "updateFieldAssociationSchemeItemParameters",
	"GET /rest/api/3/config/fieldschemes/projects":                         "getProjectsWithFieldSchemes",
	"PUT /rest/api/3/config/fieldschemes/projects":                         "associateProjectsToFieldAssociationSchemes",
	"DELETE /rest/api/3/config/fieldschemes/{id}":                          "deleteFieldAssociationScheme",
	"GET /rest/api/3/config/fieldschemes/{id}":                             "getFieldAssociationSchemeById",
	"PUT /rest/api/3/config/fieldschemes/{id}":                             "updateFieldAssociationScheme",
	"POST /rest/api/3/config/fieldschemes/{id}/clone":                      "cloneFieldAssociationScheme",
	"GET /rest/api/3/config/fieldschemes/{id}/fields":                      "searchFieldAssociationSchemeFields",
	"GET /rest/api/3/config/fieldschemes/{id}/fields/{fieldId}/parameters": "getFieldAssociationSchemeItemParameters",
	"GET /rest/api/3/config/fieldschemes/{id}/projects":                    "searchFieldAssociationSchemeProjects",
	"DELETE /rest/api/3/field/association":                                 "removeAssociations",
	"PUT /rest/api/3/field/association":                                    "createAssociations",
	"GET /rest/api/3/field/{fieldId}/association/project":                  "getFieldProjectAssociations",
	"GET /rest/api/3/projects/fields":                                      "getProjectFields",
}

var badList = httpapi.Fail(400, "Check the field, scheme and issue type IDs and the size of the request.")
var sharedContext = httpapi.Fail(409, "This project or context has separate field settings. Remove the association first.")
var missingList = httpapi.Fail(404, "Field scheme, field or project not found.")

type association struct {
	context.Context
	tx                 pgx.Tx
	viewer, origin, op string
	w                  http.ResponseWriter
	r                  *http.Request
	system             []api.FieldDetails
	id                 int64
}

func Associations(mux *http.ServeMux, accounts *auth.Service, system func(string) []api.FieldDetails) {
	for pattern, op := range associationRoutes {
		mux.HandleFunc(pattern, accounts.Require(func(w http.ResponseWriter, r *http.Request, u auth.User) error {
			if op != "getProjectFields" && !access.Administer.Allows(u.Administrator, nil) {
				return httpapi.Fail(403, "Only server administrators can manage field lists.")
			}
			a := association{Context: r.Context(), viewer: u.AccountID, origin: accounts.Origin(r), op: op, w: w, r: r}
			a.system = system(a.origin)
			if id := r.PathValue("id"); id != "" {
				n, err := strconv.ParseInt(id, 10, 64)
				if err != nil || n == 0 || n == -1<<63 {
					return badList
				}
				a.id = n
			}
			if strings.ContainsRune(r.PathValue("fieldId"), 0) {
				return badList
			}
			for k, vs := range r.URL.Query() {
				for _, v := range vs {
					if strings.ContainsRune(v, 0) {
						return badList
					}
					if k == "projectId" || k == "workTypeId" {
						if n, err := strconv.ParseInt(v, 10, 64); err != nil || n < 1 {
							return badList
						}
					}
				}
			}
			var result any
			err := pgx.BeginFunc(a, accounts.DB, func(tx pgx.Tx) error {
				a.tx = tx
				var err error
				if r.Method == "GET" {
					if _, err = LockScreens(a, tx); err != nil {
						return err
					}
					result, err = a.read()
					return err
				}
				if err = audit.Record(a, tx, u.AccountID, "api"); err != nil {
					return err
				}
				if op == "associateProjectsToFieldAssociationSchemes" || op == "createAssociations" || op == "removeAssociations" {
					return a.projects()
				}
				if err = a.lock(); err != nil {
					return err
				}
				if a.id < 0 {
					return sharedContext
				}
				switch op {
				case "updateFieldsAssociatedWithSchemes", "removeFieldsAssociatedWithSchemes":
					return a.items()
				case "updateFieldAssociationSchemeItemParameters", "removeFieldAssociationSchemeItemParameters":
					return a.parameters()
				}
				result, err = a.write()
				return err
			})
			var pg *pgconn.PgError
			if errors.Is(err, pgx.ErrNoRows) {
				return missingList
			}
			if errors.As(err, &pg) && (pg.Code == "23503" || pg.Code == "23505") {
				return httpapi.Fail(400, "The name is taken or the scheme is in use.")
			}
			if err != nil {
				return err
			}
			if rows, ok := result.([]any); ok {
				return page(w, r, a.origin, rows)
			}
			if result == nil {
				w.WriteHeader(204)
			} else {
				httpapi.JSON(w, 200, result)
			}
			return nil
		}))
	}
}

func (a association) lock() error {
	if err := changeRevision(a, a.tx); err != nil {
		return err
	}
	_, err := a.tx.Exec(a, "SELECT FROM custom_fields ORDER BY id FOR UPDATE")
	return err
}

func (a association) links(id int64) api.FieldAssociationSchemeLinksBean {
	path := a.origin + "/rest/api/3/config/fieldschemes/" + number(id)
	return api.FieldAssociationSchemeLinksBean{Associations: new(path + "/fields"), Projects: new(path + "/projects")}
}

func (a association) write() (any, error) {
	id := a.id
	if a.r.Method == "DELETE" {
		if id == 1 {
			return nil, badList
		}
		err := a.tx.QueryRow(a, "DELETE FROM field_schemes WHERE id=$1 RETURNING id", id).Scan(&id)
		return api.DeleteFieldAssociationSchemeResponse{Id: new(number(id)), Deleted: new(true)}, err
	}
	b, err := httpapi.Read[api.UpdateFieldAssociationSchemeRequest](a.w, a.r)
	if err != nil {
		return nil, err
	}
	var name, desc string
	if id != 0 {
		if err = a.tx.QueryRow(a, "SELECT name,description FROM field_schemes WHERE id=$1", id).Scan(&name, &desc); err != nil {
			return nil, err
		}
	}
	if a.r.Method == "POST" {
		name, desc = "", ""
	}
	if b.Name != nil {
		name = strings.TrimSpace(*b.Name)
	}
	if b.Description != nil {
		desc = *b.Description
	}
	if !valid(name) || strings.ContainsRune(desc, 0) {
		return nil, badName
	}
	if a.r.Method == "PUT" {
		_, err = a.tx.Exec(a, "UPDATE field_schemes SET name=$2,description=$3 WHERE id=$1", id, name, desc)
	} else {
		err = a.tx.QueryRow(a, "INSERT INTO field_schemes(name,description) VALUES($1,$2) RETURNING id", name, desc).Scan(&id)
		if err == nil && a.id != 0 {
			for _, sql := range []string{
				"INSERT INTO field_scheme_items SELECT $1,field_id,context_id,type_ids FROM field_scopes WHERE scheme_id=$2",
				"INSERT INTO field_parameters SELECT $1,field_id,type_id,required,description FROM field_parameters WHERE scheme_id=$2",
			} {
				if _, err = a.tx.Exec(a, sql, id, a.id); err != nil {
					return nil, err
				}
			}
		}
	}
	return map[string]any{"id": id, "name": name, "description": desc, "links": a.links(id)}, err
}

func (a association) read() (any, error) {
	q := a.r.URL.Query()
	out := []any{}
	switch a.op {
	case "getProjectFields":
		return a.projectFields()
	case "getFieldProjectAssociations":
		var id int64
		if err := a.tx.QueryRow(a, "SELECT id FROM custom_fields WHERE NOT trashed AND 'customfield_'||id=$1", a.r.PathValue("fieldId")).Scan(&id); err != nil {
			return nil, err
		}
		rows, err := a.tx.Query(a, `SELECT p.id::text FROM projects p WHERE p.id IN (SELECT visible_projects($1))
    AND EXISTS(SELECT FROM issue_type_scheme_items t WHERE t.scheme_id=p.issue_type_scheme_id AND EXISTS(SELECT FROM field_context($2,p.id,t.type_id))) ORDER BY p.id`, a.viewer, id)
		if err != nil {
			return nil, err
		}
		var project string
		_, err = pgx.ForEachRow(rows, []any{&project}, func() error { out = append(out, api.FieldProjectAssociation{ProjectId: new(project)}); return nil })
		return out, err
	case "getProjectsWithFieldSchemes", "searchFieldAssociationSchemeProjects":
		if a.id == 0 && !q.Has("projectId") {
			return nil, badList
		}
		if a.id != 0 {
			if err := a.checkList(); err != nil {
				return nil, err
			}
		}
		rows, err := a.tx.Query(a, `SELECT project_id,scheme_id,key,name FROM project_field_lists($1)
   WHERE ($2::bigint=0 OR scheme_id=$2) AND ($3::text[] IS NULL OR project_id::text=ANY($3))
   AND strpos(lower(key||' '||name||' '||project_id),lower($4))>0 ORDER BY project_id`, a.viewer, a.id, q["projectId"], q.Get("query"))
		if err != nil {
			return nil, err
		}
		var p, id int64
		var key, name string
		_, err = pgx.ForEachRow(rows, []any{&p, &id, &key, &name}, func() error {
			if a.id == 0 {
				out = append(out, api.GetProjectsWithFieldSchemesResponse{ProjectId: new(p), SchemeId: new(id)})
			} else {
				out = append(out, api.FieldAssociationSchemeProjectSearchResult{Id: new(number(p)), Key: new(key), Name: new(name), Deleted: new(false)})
			}
			return nil
		})
		return out, err
	case "searchFieldAssociationSchemeFields", "getFieldAssociationSchemeItemParameters":
		if err := a.checkList(); err != nil {
			return nil, err
		}
		return a.fields()
	}
	rows, err := a.tx.Query(a, `WITH members AS MATERIALIZED (SELECT * FROM project_field_lists($1)),
 lists AS (SELECT id,name,description FROM field_schemes UNION ALL SELECT scheme_id,name,'' FROM members WHERE scheme_id<0)
 SELECT id,name,description,ARRAY(SELECT project_id FROM members WHERE scheme_id=id AND project_id::text=ANY($3) ORDER BY project_id),
 CASE WHEN id<0 THEN (SELECT count(*) FROM custom_fields f WHERE NOT trashed AND EXISTS(SELECT FROM field_context(f.id,-lists.id,NULL)))
 ELSE (SELECT count(*) FROM field_scopes s JOIN custom_fields f ON f.id=s.field_id WHERE NOT f.trashed AND s.scheme_id=lists.id) END
 FROM lists WHERE ($2::bigint=0 OR id=$2) AND strpos(lower(name||' '||description),lower($4))>0 ORDER BY id`, a.viewer, a.id, q["projectId"], q.Get("query"))
	if err != nil {
		return nil, err
	}
	var id, count int64
	var name, desc string
	var matched []int64
	_, err = pgx.ForEachRow(rows, []any{&id, &name, &desc, &matched, &count}, func() error {
		if q.Has("projectId") && len(matched) == 0 {
			return nil
		}
		count += int64(len(a.system))
		links := a.links(id)
		if a.id != 0 {
			out = append(out, api.GetFieldAssociationSchemeByIdResponse{Id: new(number(id)), Name: new(name), Description: new(desc), IsDefault: new(id == 1), FieldsCount: new(count), Links: new(api.FieldAssociationSchemeLinks(links))})
		} else {
			v := api.GetFieldAssociationSchemeResponse{Id: new(id), Name: new(name), Description: new(desc), IsDefault: new(id == 1), FieldsCount: new(count), Links: &links}
			if q.Has("projectId") || q.Has("query") {
				v.MatchedFilters = &api.FieldAssociationSchemeMatchedFilters{}
				if q.Has("projectId") {
					v.MatchedFilters.ProjectIds = new(matched)
				}
				if q.Has("query") {
					v.MatchedFilters.Query = new(q.Get("query"))
				}
			}
			out = append(out, v)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if a.id != 0 {
		if len(out) == 0 {
			return nil, missingList
		}
		return out[0], nil
	}
	return out, nil
}

func (a association) checkList() error {
	if a.id < 0 {
		return a.tx.QueryRow(a, "SELECT scheme_id FROM project_field_lists($2) WHERE scheme_id=$1", a.id, a.viewer).Scan(&a.id)
	}
	return a.tx.QueryRow(a, "SELECT id FROM field_schemes WHERE id=$1", a.id).Scan(&a.id)
}
