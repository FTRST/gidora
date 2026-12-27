package fields

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/httpapi"
)

// A simple assignment edits only this project. An explicit association freezes
// the automatic copy so a second project can safely share it.
func assignScreen(ctx context.Context, tx pgx.Tx, viewer string, project int64, b api.ScreenChange) error {
	kind, id := *b.IssueTypeId, *b.Id
	var mappings map[string]int64
	var scheme int64
	var own bool
	err := tx.QueryRow(ctx, `SELECT t.id,t.mappings,t.automatic FROM projects p JOIN type_screen_schemes t ON t.id=p.type_screen_scheme_id
 WHERE p.id=$1 AND p.id IN (SELECT visible_projects($2))`, project, viewer).Scan(&scheme, &mappings, &own)
	if err != nil {
		return err
	}
	if kind == "" {
		kind = "default"
	}
	if id == "" {
		if kind == "default" {
			mappings[kind] = 1
		} else {
			delete(mappings, kind)
		}
	} else {
		n, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			return badScreen
		}
		screens := api.ScreenTypes{Default: n}
		if b.Overrides != nil {
			if err := applyOverrides(&screens, *b.Overrides); err != nil {
				return err
			}
			if err := checkScreens(ctx, tx, screens); err != nil {
				return err
			}
		}
		var chosen int64
		err = tx.QueryRow(ctx, `SELECT id FROM screen_schemes WHERE (automatic OR id=1) AND screens=$1 ORDER BY id LIMIT 1`, screens).Scan(&chosen)
		if err == pgx.ErrNoRows {
			err = tx.QueryRow(ctx, `INSERT INTO screen_schemes(name,screens,automatic) VALUES ('Screen ' || nextval('screen_choice_names'),$1,true) RETURNING id`, screens).Scan(&chosen)
		}
		if err != nil {
			return err
		}
		mappings[kind] = chosen
	}
	if own || b.Shared != nil && *b.Shared {
		_, err = tx.Exec(ctx, "UPDATE type_screen_schemes SET mappings=$1 WHERE id=$2", mappings, scheme)
	} else {
		err = tx.QueryRow(ctx, `INSERT INTO type_screen_schemes(name,mappings,automatic) VALUES('Forms ' || nextval('screen_choice_names'),$1,true) RETURNING id`, mappings).Scan(&scheme)
		if err == nil {
			_, err = tx.Exec(ctx, "UPDATE projects SET type_screen_scheme_id=$1 WHERE id=$2 AND id IN (SELECT visible_projects($3))", scheme, project, viewer)
		}
	}
	if err != nil {
		return err
	}
	return dropUnused(ctx, tx)
}

// dropUnused removes automatic schemes that nothing uses any more. Projects in the
// trash still count.
func dropUnused(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, "DELETE FROM type_screen_schemes t WHERE automatic AND NOT EXISTS (SELECT FROM projects WHERE type_screen_scheme_id=t.id)"); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `DELETE FROM screen_schemes ss WHERE automatic AND NOT EXISTS (SELECT FROM type_screen_schemes t WHERE EXISTS(SELECT FROM jsonb_each_text(t.mappings) WHERE value=ss.id::text))`)
	return err
}

func (s screenRequest) associate() error {
	b, err := httpapi.Read[api.IssueTypeScreenSchemeProjectAssociation](s.w, s.r)
	if err != nil {
		return err
	}
	if b.ProjectId == nil || !valid(*b.ProjectId) {
		return badScreen
	}
	id := "1"
	if b.IssueTypeScreenSchemeId != nil {
		id = *b.IssueTypeScreenSchemeId
	}
	if !valid(id) {
		return badScreen
	}
	var p int64
	if err = s.tx.QueryRow(s, "SELECT id FROM projects WHERE id::text=$1 AND id IN (SELECT visible_projects($2)) FOR UPDATE", *b.ProjectId, s.viewer).Scan(&p); err != nil {
		return err
	}
	if err = changeRevision(s, s.tx); err != nil {
		return err
	}
	var scheme int64
	if err = s.tx.QueryRow(s, "UPDATE type_screen_schemes SET automatic=false WHERE id::text=$1 RETURNING id", id).Scan(&scheme); err != nil {
		return err
	}
	_, err = s.tx.Exec(s, "UPDATE projects SET type_screen_scheme_id=$1 WHERE id=$2 AND id IN (SELECT visible_projects($3))", scheme, p, s.viewer)
	if err != nil {
		return err
	}
	return dropUnused(s, s.tx)
}

func (s screenRequest) scheme() (any, error) {
	r, tx := s.r, s.tx
	if r.Method == "GET" {
		return s.listSchemes()
	}
	if !strings.Contains(s.op, "IssueType") && s.op != "updateDefaultScreenScheme" {
		return s.screenScheme()
	}
	id := r.PathValue("issueTypeScreenSchemeId")
	var name, description string
	mappings := map[string]int64{}
	if id != "" {
		if err := tx.QueryRow(s, "SELECT name,description,mappings FROM type_screen_schemes WHERE id::text=$1", id).Scan(&name, &description, &mappings); err != nil {
			return nil, err
		}
	}
	var changes []api.IssueTypeScreenSchemeMapping
	switch s.op {
	case "deleteIssueTypeScreenScheme":
		if id == "1" {
			return nil, badScreen
		}
		_, err := tx.Exec(s, "DELETE FROM type_screen_schemes WHERE id::text=$1", id)
		return nil, err
	case "createIssueTypeScreenScheme":
		b, err := httpapi.Read[api.IssueTypeScreenSchemeDetails](s.w, r)
		if err != nil {
			return nil, err
		}
		if b.Name == nil {
			return nil, badName
		}
		name = *b.Name
		if b.Description != nil {
			description = *b.Description
		}
		changes = deref(b.IssueTypeMappings)
	case "updateIssueTypeScreenScheme":
		b, err := httpapi.Read[api.IssueTypeScreenSchemeUpdateDetails](s.w, r)
		if err != nil {
			return nil, err
		}
		if b.Name != nil {
			name = *b.Name
		}
		if b.Description != nil {
			description = *b.Description
		}
	case "appendMappingsForIssueTypeScreenScheme":
		b, err := httpapi.Read[api.IssueTypeScreenSchemeMappingDetails](s.w, r)
		if err != nil {
			return nil, err
		}
		changes = deref(b.IssueTypeMappings)
		if len(changes) == 0 {
			return nil, badScreen
		}
	case "updateDefaultScreenScheme":
		b, err := httpapi.Read[api.UpdateDefaultScreenScheme](s.w, r)
		if err != nil {
			return nil, err
		}
		if b.ScreenSchemeId == nil {
			return nil, badScreen
		}
		delete(mappings, "default")
		changes = []api.IssueTypeScreenSchemeMapping{{IssueTypeId: new("default"), ScreenSchemeId: b.ScreenSchemeId}}
	case "removeMappingsFromIssueTypeScreenScheme":
		b, err := httpapi.Read[api.IssueTypeIds](s.w, r)
		if err != nil {
			return nil, err
		}
		if len(deref(b.IssueTypeIds)) == 0 {
			return nil, badScreen
		}
		for _, kind := range *b.IssueTypeIds {
			if kind == "default" || mappings[kind] == 0 {
				return nil, badScreen
			}
			delete(mappings, kind)
		}
	}
	var kinds []string
	for _, m := range changes {
		if m.IssueTypeId == nil || m.ScreenSchemeId == nil {
			return nil, badScreen
		}
		n, err := strconv.ParseInt(*m.ScreenSchemeId, 10, 64)
		if err != nil || n <= 0 || mappings[*m.IssueTypeId] != 0 {
			return nil, badScreen
		}
		if *m.IssueTypeId != "default" {
			kinds = append(kinds, *m.IssueTypeId)
		}
		mappings[*m.IssueTypeId] = n
	}
	if _, err := typeIDs(s, tx, s.viewer, kinds); err != nil {
		return nil, err
	}
	if mappings["default"] == 0 {
		return nil, badScreen
	}
	var ok bool
	if err := tx.QueryRow(s, `SELECT NOT EXISTS(SELECT FROM jsonb_each_text($1::jsonb) WHERE value::bigint NOT IN (SELECT id FROM screen_schemes))`, mappings).Scan(&ok); err != nil {
		return nil, err
	}
	if !ok {
		return nil, badScreen
	}
	name = strings.TrimSpace(name)
	if !valid(name) || strings.ContainsRune(description, 0) {
		return nil, badName
	}
	if id == "" {
		err := tx.QueryRow(s, "INSERT INTO type_screen_schemes(name,description,mappings) VALUES($1,$2,$3) RETURNING id::text", name, description, mappings).Scan(&id)
		return api.IssueTypeScreenSchemeId{Id: &id}, err
	}
	_, err := tx.Exec(s, "UPDATE type_screen_schemes SET name=$1,description=$2,mappings=$3,automatic=false WHERE id::text=$4", name, description, mappings, id)
	return nil, err
}

func (s screenRequest) screenScheme() (any, error) {
	id := s.r.PathValue("screenSchemeId")
	var name, description string
	var screens api.ScreenTypes
	if id == "" {
		b, err := httpapi.Read[api.ScreenSchemeDetails](s.w, s.r)
		if err != nil {
			return nil, err
		}
		if b.Name == nil {
			return nil, badName
		}
		name, screens = *b.Name, b.Screens
		if b.Description != nil {
			description = *b.Description
		}
	} else {
		if err := s.tx.QueryRow(s, "SELECT name,description,screens FROM screen_schemes WHERE id::text=$1", id).Scan(&name, &description, &screens); err != nil {
			return nil, err
		}
		if s.op == "deleteScreenScheme" {
			tag, err := s.tx.Exec(s, `DELETE FROM screen_schemes WHERE id<>1 AND id::text=$1 AND NOT EXISTS(SELECT FROM type_screen_schemes t,jsonb_each_text(t.mappings) m WHERE m.value=$1)`, id)
			if err == nil && tag.RowsAffected() == 0 {
				return nil, badScreen
			}
			return nil, err
		}
		b, err := httpapi.Read[api.UpdateScreenSchemeDetails](s.w, s.r)
		if err != nil {
			return nil, err
		}
		if b.Name != nil {
			name = *b.Name
		}
		if b.Description != nil {
			description = *b.Description
		}
		if v := b.Screens; v != nil {
			if v.Default != nil {
				screens.Default, err = strconv.ParseInt(*v.Default, 10, 64)
				if err != nil {
					return nil, badScreen
				}
			}
			if err := applyOverrides(&screens, *v); err != nil {
				return nil, err
			}
		}
	}
	name = strings.TrimSpace(name)
	if !valid(name) || strings.ContainsRune(description, 0) {
		return nil, badName
	}
	if err := checkScreens(s, s.tx, screens); err != nil {
		return nil, err
	}
	if id == "" {
		var n int64
		err := s.tx.QueryRow(s, "INSERT INTO screen_schemes(name,description,screens) VALUES($1,$2,$3) RETURNING id", name, description, screens).Scan(&n)
		return api.ScreenSchemeId{Id: &n}, err
	}
	_, err := s.tx.Exec(s, "UPDATE screen_schemes SET name=$1,description=$2,screens=$3,automatic=false WHERE id::text=$4", name, description, screens, id)
	return nil, err
}

func (s screenRequest) listSchemes() (any, error) {
	q := s.r.URL.Query()
	order, err := screenOrder(q)
	if err != nil {
		return nil, err
	}
	out := screenPage{}
	if s.op == "getProjectsForIssueTypeScreenScheme" {
		id := s.r.PathValue("issueTypeScreenSchemeId")
		var exists bool
		if err := s.tx.QueryRow(s, "SELECT EXISTS(SELECT FROM type_screen_schemes WHERE id::text=$1)", id).Scan(&exists); err != nil {
			return nil, err
		}
		if !exists {
			return nil, noScreen
		}
		rows, err := s.tx.Query(s, `SELECT id::text,key,name FROM projects WHERE type_screen_scheme_id::text=$1 AND id IN (SELECT visible_projects($2)) ORDER BY id`, id, s.viewer)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var p api.ProjectDetails
			if err := rows.Scan(&p.Id, &p.Key, &p.Name); err != nil {
				return nil, err
			}
			if strings.Contains(strings.ToLower(*p.Name+" "+*p.Key), strings.ToLower(q.Get("query"))) {
				out = append(out, p)
			}
		}
		return out, rows.Err()
	}
	var expanded map[int64][]api.IssueTypeScreenScheme
	if s.op == "getScreenSchemes" && strings.Contains(q.Get("expand"), "issueTypeScreenSchemes") {
		expanded = map[int64][]api.IssueTypeScreenScheme{}
		rows, err := s.tx.Query(s, `SELECT DISTINCT m.value::bigint,t.id::text,t.name,t.description
            FROM type_screen_schemes t,jsonb_each_text(t.mappings) m ORDER BY 1,2`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var t api.IssueTypeScreenScheme
			if err := rows.Scan(&id, &t.Id, &t.Name, &t.Description); err != nil {
				return nil, err
			}
			expanded[id] = append(expanded[id], t)
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}

	}
	query := "SELECT id,name,description,mappings FROM type_screen_schemes ORDER BY " + order
	if s.op == "getScreenSchemes" {
		query = "SELECT id,name,description,screens FROM screen_schemes ORDER BY " + order
	}
	rows, err := s.tx.Query(s, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var n int64
		var name, description string
		var choices map[string]int64
		if err := rows.Scan(&n, &name, &description, &choices); err != nil {
			return nil, err
		}
		id := number(n)
		if !includes(q, "id", id) || !includes(q, "issueTypeScreenSchemeId", id) || !strings.Contains(strings.ToLower(name), strings.ToLower(q.Get("queryString"))) {
			continue
		}
		scheme := api.IssueTypeScreenScheme{Id: id, Name: name, Description: &description}
		switch s.op {
		case "getScreenSchemes":
			screens := api.ScreenTypes{Default: choices["default"]}
			if v := choices["create"]; v != 0 {
				screens.Create = &v
			}
			if v := choices["edit"]; v != 0 {
				screens.Edit = &v
			}
			if v := choices["view"]; v != 0 {
				screens.View = &v
			}
			item := api.ScreenScheme{Id: &n, Name: &name, Description: &description, Screens: &screens}
			if expanded != nil {
				groups := expanded[n]
				if groups == nil {
					groups = []api.IssueTypeScreenScheme{}
				}
				item.IssueTypeScreenSchemes = &api.PageBeanIssueTypeScreenScheme{Values: &groups, Total: new(int64(len(groups))), IsLast: new(true)}
			}
			out = append(out, item)
		case "getIssueTypeScreenSchemeMappings":
			keys := make([]string, 0, len(choices))
			for k := range choices {
				keys = append(keys, k)
			}
			slices.Sort(keys)
			for _, k := range keys {
				out = append(out, api.IssueTypeScreenSchemeItem{IssueTypeId: k, IssueTypeScreenSchemeId: id, ScreenSchemeId: number(choices[k])})
			}
		default:
			out = append(out, scheme)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if s.op == "getIssueTypeScreenSchemeProjectAssociations" {
		if !q.Has("projectId") {
			return nil, badScreen
		}
		rows, err := s.tx.Query(s, `SELECT type_screen_scheme_id::text,array_agg(id::text ORDER BY id) FROM projects WHERE id IN (SELECT visible_projects($1)) AND id::text=ANY($2) GROUP BY type_screen_scheme_id`, s.viewer, q["projectId"])
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		projects := map[string][]string{}
		for rows.Next() {
			var id string
			var ids []string
			if err := rows.Scan(&id, &ids); err != nil {
				return nil, err
			}
			projects[id] = ids
		}
		result := screenPage{}
		for _, v := range out {
			t := v.(api.IssueTypeScreenScheme)
			if ids := projects[t.Id]; len(ids) > 0 {
				result = append(result, api.IssueTypeScreenSchemesProjects{IssueTypeScreenScheme: t, ProjectIds: ids})
			}
		}
		return result, rows.Err()
	}
	return out, nil
}

func applyOverrides(screens *api.ScreenTypes, v api.UpdateScreenTypes) error {
	for _, pair := range []struct {
		value *string
		dest  **int64
	}{{v.Create, &screens.Create}, {v.Edit, &screens.Edit}, {v.View, &screens.View}} {
		if pair.value == nil {
			continue
		}
		if *pair.value == "default" || *pair.value == "" {
			*pair.dest = nil
			continue
		}
		n, err := strconv.ParseInt(*pair.value, 10, 64)
		if err != nil {
			return badScreen
		}
		*pair.dest = &n
	}
	return nil
}

func checkScreens(ctx context.Context, tx pgx.Tx, screens api.ScreenTypes) error {
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM jsonb_each_text($1::jsonb) WHERE value::bigint NOT IN (SELECT id FROM screens))`, screens).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return badScreen
	}

	return nil
}
