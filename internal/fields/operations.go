package fields

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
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

var badScreen = httpapi.Fail(400, "Check the screen, tab and field choices.")
var noScreen = httpapi.Fail(404, "Screen, scheme, project or field not found.")

func number(id int64) string { return strconv.FormatInt(id, 10) }

type screenRequest struct {
	context.Context
	tx     pgx.Tx
	viewer string
	w      http.ResponseWriter
	r      *http.Request
	op     string
}

type screenPage []any

func PublishedScreens(mux *http.ServeMux, accounts *auth.Service) {
	routes := map[string]string{
		"GET /rest/api/3/field/{fieldId}/screens":                                         "getScreensForField",
		"GET /rest/api/3/issuetypescreenscheme":                                           "getIssueTypeScreenSchemes",
		"POST /rest/api/3/issuetypescreenscheme":                                          "createIssueTypeScreenScheme",
		"GET /rest/api/3/issuetypescreenscheme/mapping":                                   "getIssueTypeScreenSchemeMappings",
		"GET /rest/api/3/issuetypescreenscheme/project":                                   "getIssueTypeScreenSchemeProjectAssociations",
		"PUT /rest/api/3/issuetypescreenscheme/project":                                   "assignIssueTypeScreenSchemeToProject",
		"DELETE /rest/api/3/issuetypescreenscheme/{issueTypeScreenSchemeId}":              "deleteIssueTypeScreenScheme",
		"PUT /rest/api/3/issuetypescreenscheme/{issueTypeScreenSchemeId}":                 "updateIssueTypeScreenScheme",
		"PUT /rest/api/3/issuetypescreenscheme/{issueTypeScreenSchemeId}/mapping":         "appendMappingsForIssueTypeScreenScheme",
		"PUT /rest/api/3/issuetypescreenscheme/{issueTypeScreenSchemeId}/mapping/default": "updateDefaultScreenScheme",
		"POST /rest/api/3/issuetypescreenscheme/{issueTypeScreenSchemeId}/mapping/remove": "removeMappingsFromIssueTypeScreenScheme",
		"GET /rest/api/3/issuetypescreenscheme/{issueTypeScreenSchemeId}/project":         "getProjectsForIssueTypeScreenScheme",
		"GET /rest/api/3/screens":                                                         "getScreens",
		"POST /rest/api/3/screens":                                                        "createScreen",
		"GET /rest/api/3/screens/tabs":                                                    "getBulkScreenTabs",
		"DELETE /rest/api/3/screens/{screenId}":                                           "deleteScreen",
		"PUT /rest/api/3/screens/{screenId}":                                              "updateScreen",
		"GET /rest/api/3/screens/{screenId}/availableFields":                              "getAvailableScreenFields",
		"GET /rest/api/3/screens/{screenId}/tabs":                                         "getAllScreenTabs",
		"POST /rest/api/3/screens/{screenId}/{part}":                                      "addScreenTab",
		"DELETE /rest/api/3/screens/{screenId}/tabs/{tabId}":                              "deleteScreenTab",
		"PUT /rest/api/3/screens/{screenId}/tabs/{tabId}":                                 "renameScreenTab",
		"GET /rest/api/3/screens/{screenId}/tabs/{tabId}/fields":                          "getAllScreenTabFields",
		"POST /rest/api/3/screens/{screenId}/tabs/{tabId}/fields":                         "addScreenTabField",
		"DELETE /rest/api/3/screens/{screenId}/tabs/{tabId}/fields/{id}":                  "removeScreenTabField",
		"POST /rest/api/3/screens/{screenId}/tabs/{tabId}/fields/{id}/move":               "moveScreenTabField",
		"POST /rest/api/3/screens/{screenId}/tabs/{tabId}/move/{pos}":                     "moveScreenTab",
		"GET /rest/api/3/screenscheme":                                                    "getScreenSchemes",
		"POST /rest/api/3/screenscheme":                                                   "createScreenScheme",
		"DELETE /rest/api/3/screenscheme/{screenSchemeId}":                                "deleteScreenScheme",
		"PUT /rest/api/3/screenscheme/{screenSchemeId}":                                   "updateScreenScheme",
	}
	for pattern, operation := range routes {
		mux.HandleFunc(pattern, accounts.Require(func(w http.ResponseWriter, r *http.Request, u auth.User) error {
			if !access.Administer.Allows(u.Administrator, nil) {
				return httpapi.Fail(403, "Only server administrators can manage screens.")
			}
			op := operation
			// The two POST paths overlap at addToDefault/tabs.
			if op == "addScreenTab" {
				if r.PathValue("screenId") == "addToDefault" {
					op = "addFieldToDefaultScreen"
					r.SetPathValue("screenId", "1")
					r.SetPathValue("fieldId", r.PathValue("part"))
				} else if r.PathValue("part") != "tabs" {
					return noScreen
				}
			}
			for _, key := range []string{"id", "screenId", "tabId", "projectId", "issueTypeScreenSchemeId"} {
				for _, value := range r.URL.Query()[key] {
					if n, err := strconv.ParseInt(value, 10, 64); err != nil || n < 1 {
						return badScreen
					}
				}
			}
			for _, scope := range r.URL.Query()["scope"] {
				if !api.GetScreensParamsScope(scope).Valid() {
					return badScreen
				}
			}
			for _, key := range []string{"screenId", "screenSchemeId", "issueTypeScreenSchemeId", "projectKey"} {
				if strings.ContainsRune(r.PathValue(key)+r.URL.Query().Get(key), 0) {
					return badScreen
				}
			}
			var out any
			err := pgx.BeginFunc(r.Context(), accounts.DB, func(tx pgx.Tx) error {
				s := screenRequest{r.Context(), tx, u.AccountID, w, r, op}
				if r.Method == "GET" {
					if _, err := LockScreens(s, tx); err != nil {
						return err
					}
				} else {
					if err := audit.Record(s, tx, s.viewer, "api"); err != nil {
						return err
					}
					if op == "assignIssueTypeScreenSchemeToProject" {
						return s.associate()
					}
					if err := changeRevision(s, tx); err != nil {
						return err
					}
				}
				var err error
				if strings.Contains(op, "Scheme") {
					out, err = s.scheme()
				} else {
					out, err = s.screen()
				}
				return err
			})
			var pg *pgconn.PgError
			if errors.Is(err, pgx.ErrNoRows) {
				return noScreen
			}
			if errors.As(err, &pg) && (pg.Code == "23505" || pg.Code == "23503") {
				return httpapi.Fail(400, "Name taken or scheme in use.")
			}
			if err != nil {
				return err
			}
			if list, ok := out.(screenPage); ok {
				return page(w, r, accounts.Origin(r), []any(list))
			}
			if out == nil {
				w.WriteHeader(204)
				return nil
			}
			status := 200
			if strings.HasPrefix(op, "create") {
				status = 201
			}
			httpapi.JSON(w, status, out)
			return nil
		}))
	}
}

func deleteScreen(ctx context.Context, tx pgx.Tx, id string, status int) error {
	for _, use := range []struct{ kind, query string }{
		{"workflows", `SELECT ARRAY(SELECT name FROM workflows w WHERE EXISTS (
 SELECT FROM jsonb_array_elements(w.transitions) t WHERE t #>> '{transitionScreen,parameters,screenId}' = $1) ORDER BY name)`},
		{"schemes", `SELECT ARRAY(SELECT name FROM screen_schemes WHERE EXISTS(SELECT FROM jsonb_each_text(screens) WHERE value=$1) ORDER BY name)`},
	} {
		var names []string
		if err := tx.QueryRow(ctx, use.query, id).Scan(&names); err != nil {
			return err
		}
		if len(names) > 0 {
			return httpapi.Fail(status, "First remove the screen from these "+use.kind+": "+strings.Join(names, ", ")+".")
		}
	}
	if id == "1" {
		return httpapi.Fail(status, "The default screen cannot be deleted.")
	}
	_, err := tx.Exec(ctx, "DELETE FROM screens WHERE id::text=$1", id)
	return err
}

func setTabs(ctx context.Context, tx pgx.Tx, s *api.IssueScreen, tabs []api.ScreenableTab) error {
	old := map[string]bool{}
	for _, t := range deref(s.Tabs) {
		old[number(*t.Id)] = true
	}
	ids := map[string]string{}
	names := map[string]bool{}
	if len(tabs) == 0 {
		return badScreen
	}
	for i, t := range tabs {
		name := strings.TrimSpace(t.Name)
		if !valid(name) || names[strings.ToLower(name)] {
			return httpapi.Invalid(map[string]string{"tabs": "Choose a different name for each tab."})
		}
		names[strings.ToLower(name)] = true
		tabs[i].Name = name
		if t.Id == nil {
			return badScreen
		}
		key := number(*t.Id)
		if ids[key] != "" {
			return badScreen
		}
		if *t.Id < 0 {
			var id int64
			if err := tx.QueryRow(ctx, "SELECT nextval('screen_tab_ids')").Scan(&id); err != nil {
				return err
			}
			tabs[i].Id = &id
		} else if !old[key] {
			return badScreen
		}
		ids[key] = number(*tabs[i].Id)
	}
	for i, f := range s.Fields {
		if f.TabId == nil {
			continue
		}
		id := ids[*f.TabId]
		if id == "" {
			if !old[*f.TabId] {
				return badScreen
			}
			id = number(*tabs[0].Id)
		}
		s.Fields[i].TabId = &id
	}
	s.Tabs = &tabs
	return nil
}

func normalizeTabs(s *api.IssueScreen) error {
	tabs := deref(s.Tabs)
	positions := map[string]int{}
	for i, t := range tabs {
		positions[number(*t.Id)] = i
	}
	for i, f := range s.Fields {
		if f.TabId == nil {
			if len(tabs) > 0 {
				s.Fields[i].TabId = new(number(*tabs[0].Id))
			}
		} else if _, ok := positions[*f.TabId]; !ok {
			return badScreen
		}
	}
	if len(tabs) > 1 {
		slices.SortStableFunc(s.Fields, func(a, b api.IssueScreenField) int { return positions[*a.TabId] - positions[*b.TabId] })
	}
	return nil
}

func screenOrder(q url.Values) (string, error) {
	switch strings.TrimSpace(q.Get("orderBy")) {
	case "", "id", "+id":
		return "id", nil
	case "-id":
		return "id DESC", nil
	case "name", "+name":
		return "lower(name),id", nil
	case "-name":
		return "lower(name) DESC,id", nil
	}
	return "", badScreen
}

func includes(q url.Values, key, id string) bool { return !q.Has(key) || slices.Contains(q[key], id) }

func (s screenRequest) screen() (any, error) {
	r, tx := s.r, s.tx
	q := r.URL.Query()
	id := r.PathValue("screenId")
	if key := q.Get("projectKey"); key != "" {
		var exists bool
		if err := tx.QueryRow(s, "SELECT EXISTS (SELECT FROM projects WHERE id=project_with_key($1) AND id IN (SELECT visible_projects($2)))", key, s.viewer).Scan(&exists); err != nil {
			return nil, err
		}
		if !exists {
			return nil, noScreen
		}
	}
	var a api.IssueScreen
	var description string
	if id != "" {
		a.Id = id
		if err := tx.QueryRow(s, "SELECT name,description,tabs,fields FROM screens WHERE id::text=$1", id).Scan(&a.Name, &description, &a.Tabs, &a.Fields); err != nil {
			return nil, err
		}
		if err := normalizeTabs(&a); err != nil {
			return nil, err
		}
	}
	switch s.op {
	case "deleteScreen":
		return nil, deleteScreen(s, tx, id, 400)
	case "createScreen", "updateScreen":
		b, err := httpapi.Read[api.UpdateScreenDetails](s.w, r)
		if err != nil {
			return nil, err
		}
		if b.Name != nil {
			a.Name = strings.TrimSpace(*b.Name)
		}
		if b.Description != nil {
			description = *b.Description
		}
		if !valid(a.Name) || strings.ContainsRune(description, 0) {
			return nil, badName
		}
		var n int64
		if id == "" {
			err = tx.QueryRow(s, "INSERT INTO screens(name,description,fields) VALUES($1,$2,'[]') RETURNING id", a.Name, description).Scan(&n)
		} else {
			err = tx.QueryRow(s, "UPDATE screens SET name=$1,description=$2 WHERE id::text=$3 RETURNING id", a.Name, description, id).Scan(&n)
		}
		return api.Screen{Id: &n, Name: &a.Name, Description: &description}, err
	}
	var names map[string]string
	if strings.Contains(s.op, "Field") {
		var err error
		names, err = screenFields(s, tx)
		if err != nil {
			return nil, err
		}
	}
	if id == "" {
		return s.screenList(names)
	}
	tabs := *a.Tabs
	tabID := r.PathValue("tabId")
	if s.op == "addFieldToDefaultScreen" {
		tabID = number(*tabs[0].Id)
	}
	index := slices.IndexFunc(tabs, func(t api.ScreenableTab) bool { return number(*t.Id) == tabID })
	if tabID != "" && index < 0 {
		return nil, noScreen
	}
	var result any
	var err error
	switch s.op {
	case "getAllScreenTabs":
		return tabs, nil
	case "addScreenTab", "renameScreenTab":
		t, err := httpapi.Read[api.ScreenableTab](s.w, r)
		if err != nil {
			return nil, err
		}
		if index < 0 {
			index = len(tabs)
			tabs = append(tabs, api.ScreenableTab{Id: new(int64(-1))})
		}
		tabs[index].Name = t.Name
		if err := setTabs(s, tx, &a, tabs); err != nil {
			return nil, err
		}
		result = tabs[index]
	case "deleteScreenTab":
		if len(tabs) == 1 {
			return nil, badScreen
		}
		next := slices.Delete(slices.Clone(tabs), index, index+1)
		if err := setTabs(s, tx, &a, next); err != nil {
			return nil, err
		}
	case "moveScreenTab":
		pos, err := strconv.Atoi(r.PathValue("pos"))
		if err != nil || pos < 0 || pos >= len(tabs) {
			return nil, badScreen
		}
		t := tabs[index]
		tabs = slices.Insert(slices.Delete(tabs, index, index+1), pos, t)
		a.Tabs = &tabs
	default:
		result, err = s.tabFields(&a, tabID, names)
		if err != nil || r.Method == "GET" {
			return result, err
		}
	}
	if err := normalizeTabs(&a); err != nil {
		return nil, err
	}
	_, err = tx.Exec(s, "UPDATE screens SET tabs=$1,fields=$2 WHERE id::text=$3", a.Tabs, a.Fields, id)
	return result, err
}

func (s screenRequest) screenList(names map[string]string) (any, error) {
	q := s.r.URL.Query()
	key := s.r.PathValue("fieldId")
	if key != "" && names[key] == "" {
		return nil, noScreen
	}
	order, err := screenOrder(q)
	if err != nil {
		return nil, err
	}
	rows, err := s.tx.Query(s, "SELECT id,name,description,tabs,fields FROM screens ORDER BY "+order)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := screenPage{}
	for rows.Next() {
		var id int64
		var name, description string
		var tabs []api.ScreenableTab
		var fields []api.IssueScreenField
		if err := rows.Scan(&id, &name, &description, &tabs, &fields); err != nil {
			return nil, err
		}
		if !includes(q, "id", number(id)) || !includes(q, "screenId", number(id)) || !includes(q, "scope", "GLOBAL") || !strings.Contains(strings.ToLower(name), strings.ToLower(q.Get("queryString"))) {
			continue
		}
		switch s.op {
		case "getBulkScreenTabs":
			tabs = slices.DeleteFunc(tabs, func(t api.ScreenableTab) bool { return !includes(q, "tabId", number(*t.Id)) })
			if len(tabs) > 0 {
				list = append(list, map[string]any{"screenId": id, "tabs": tabs})
			}
		case "getScreensForField":
			for _, f := range fields {
				if f.Key != key {
					continue
				}
				for _, t := range tabs {
					if f.TabId == nil || *f.TabId == number(*t.Id) {
						list = append(list, api.ScreenWithTab{Id: &id, Name: &name, Description: &description, Tab: &t})
						break
					}
				}
			}
		default:
			list = append(list, api.Screen{Id: &id, Name: &name, Description: &description})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if s.op == "getBulkScreenTabs" {
		if q.Has("maxResult") {
			q.Set("maxResults", q.Get("maxResult"))
		}
		start, size, err := httpapi.Page(q, 100, 100)
		if err != nil {
			return nil, err
		}
		return httpapi.Slice([]any(list), start, size), nil
	}
	return list, nil
}

func (s screenRequest) tabFields(a *api.IssueScreen, tab string, names map[string]string) (any, error) {
	field := func(key string) api.ScreenableField { return api.ScreenableField{Id: &key, Name: new(names[key])} }
	list := []api.ScreenableField{}
	positions := []int{}
	present := map[string]bool{}
	for i, f := range a.Fields {
		present[f.Key] = true
		if *f.TabId == tab && names[f.Key] != "" {
			positions = append(positions, i)
			list = append(list, field(f.Key))
		}
	}
	switch s.op {
	case "getAllScreenTabFields":
		return list, nil
	case "getAvailableScreenFields":
		for key := range names {
			if !present[key] {
				list = append(list, field(key))
			}
		}
		slices.SortFunc(list, func(a, b api.ScreenableField) int { return strings.Compare(*a.Id, *b.Id) })
		return list, nil
	case "addScreenTabField", "addFieldToDefaultScreen":
		key := s.r.PathValue("fieldId")
		if key == "" {
			b, err := httpapi.Read[api.AddFieldBean](s.w, s.r)
			if err != nil {
				return nil, err
			}
			key = b.FieldId
		}
		if present[key] || names[key] == "" {
			return nil, badScreen
		}
		a.Fields = append(a.Fields, api.IssueScreenField{Key: key, TabId: &tab, Create: true, Edit: true, Page: true})
		return field(key), nil
	}
	at := slices.IndexFunc(list, func(f api.ScreenableField) bool { return *f.Id == s.r.PathValue("id") })
	if at < 0 {
		return nil, noScreen
	}
	from := positions[at]
	if s.op == "removeScreenTabField" {
		a.Fields = slices.Delete(a.Fields, from, from+1)
		return nil, nil
	}
	b, err := httpapi.Read[api.MoveFieldBean](s.w, s.r)
	if err != nil {
		return nil, err
	}
	if (b.After == nil) == (b.Position == nil) {
		return nil, badScreen
	}
	to := at
	if b.After != nil {
		after := *b.After
		if u, err := url.Parse(after); err == nil {
			after = u.Path[strings.LastIndex(u.Path, "/")+1:]
		}
		to = slices.IndexFunc(list, func(f api.ScreenableField) bool { return *f.Id == after })
		if to < 0 || to == at {
			return nil, badScreen
		}
		if to < at {
			to++
		}
	} else {
		switch *b.Position {
		case "Earlier":
			to = max(0, at-1)
		case "Later":
			to = min(len(list)-1, at+1)
		case "First":
			to = 0
		case "Last":
			to = len(list) - 1
		default:
			return nil, badScreen
		}
	}
	f := a.Fields[from]
	a.Fields = slices.Insert(slices.Delete(a.Fields, from, from+1), positions[to], f)
	return nil, nil
}

func screenFields(ctx context.Context, tx pgx.Tx) (map[string]string, error) {
	names := map[string]string{
		"description": "Description", "priority": "Priority", "labels": "Labels", "timetracking": "Time tracking",
		"components": "Components", "versions": "Affects versions", "fixVersions": "Fix versions", "duedate": "Due date",
		"assignee": "Assignee", "reporter": "Reporter", "comment": "Comment", "resolution": "Resolution",
	}
	custom, err := List(ctx, tx, nil)
	if err != nil {
		return nil, err
	}
	for _, f := range custom {
		names[f.Key()] = f.Name
	}
	return names, nil
}
