package users

import (
	"io"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/mail"
	"github.com/occupysaas/gidora/internal/notifications"
)

func (s *Service) peopleRoutes(mux *http.ServeMux) {
	for pattern, h := range map[string]func(http.ResponseWriter, *http.Request, auth.User) error{
		"GET /rest/api/3/users":                              s.active,
		"GET /rest/api/3/user/picker":                        s.picker,
		"GET /rest/api/3/groupuserpicker":                    s.picker,
		"GET /rest/api/3/user/assignable/multiProjectSearch": s.multi,
		"GET /rest/api/3/user/permission/search":             s.byPermission,
		"GET /rest/api/3/user/search/query":                  s.byQuery,
		"GET /rest/api/3/mypreferences/locale":               s.preference,
		"GET /rest/api/3/mypreferences":                      s.preference,
		"PUT /rest/api/3/mypreferences":                      s.preference,
		"DELETE /rest/api/3/mypreferences":                   s.preference,
	} {
		mux.HandleFunc(pattern, s.Auth.Require(func(w http.ResponseWriter, r *http.Request, u auth.User) error {
			if strings.Contains(r.URL.RawQuery, "%00") {
				return httpapi.Fail(400, "Remove zero characters.")
			}
			return h(w, r, u)
		}))
	}
}

func (s *Service) active(w http.ResponseWriter, r *http.Request, u auth.User) error {
	return s.reply(w, r, u, " AND u.active")
}

func (s *Service) picker(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := r.URL.Query()
	if !q.Has("query") || q.Has("fieldId") || q.Has("projectId") || q.Has("issueTypeId") {
		return httpapi.Fail(400, "Send a name without field filters.")
	}
	_, size, err := httpapi.Page(q, 50, 100)
	if err != nil {
		return err
	}
	exclude := append(append([]string{}, q["excludeAccountIds"]...), q["exclude"]...)
	rows, err := s.DB.Query(r.Context(), `SELECT u.account_id,u.display_name,count(*) OVER ()`+from+`
		AND u.active AND strpos(lower(u.display_name),lower($2))>0 AND u.account_id<>ALL($3)
		ORDER BY lower(u.display_name),u.account_id LIMIT $4`, u.AccountID, q.Get("query"), exclude, max(1, size))
	if err != nil {
		return err
	}
	var total int32
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (v api.UserPickerUser, err error) {
		err = row.Scan(&v.AccountId, &v.DisplayName, &total)
		return v, err
	})
	if err != nil {
		return err
	}
	list = httpapi.Slice(list, 0, size)
	people := api.FoundUsers{Users: &list, Total: &total}
	if strings.HasSuffix(r.URL.Path, "/picker") {
		httpapi.JSON(w, 200, people)
		return nil
	}
	fold, err := httpapi.Bool(q, "caseInsensitive")
	if err != nil {
		return err
	}
	rows, err = s.DB.Query(r.Context(), `SELECT id::text,name,count(*) OVER () FROM groups
		WHERE strpos(name,$1)>0 OR $2 AND strpos(lower(name),lower($1))>0 ORDER BY lower(name) LIMIT $3`, q.Get("query"), fold, max(1, size))
	if err != nil {
		return err
	}
	var count int32
	groups, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (g api.FoundGroup, err error) {
		return g, row.Scan(&g.GroupId, &g.Name, &count)
	})
	if err != nil {
		return err
	}
	groups = httpapi.Slice(groups, 0, size)
	httpapi.JSON(w, 200, api.FoundUsersAndGroups{Users: &people, Groups: &api.FoundGroups{Groups: &groups, Total: &count}})
	return nil
}

const byName = ` AND u.active AND strpos(lower(u.display_name),lower($4))>0 AND ($5::text='' OR u.account_id=$5)`

func (s *Service) multi(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := r.URL.Query()
	keys := strings.Split(q.Get("projectKeys"), ",")
	if len(keys) > 100 || q.Get("projectKeys") == "" || !q.Has("query") && q.Get("accountId") == "" {
		return httpapi.Fail(400, "Send up to 100 projects and a query or account ID.")
	}
	var ids []int64
	err := s.DB.QueryRow(r.Context(), `SELECT ARRAY(SELECT p.id FROM unnest($2::text[]) k JOIN projects p ON p.id=project_with_key(k)
		WHERE p.id IN (SELECT visible_projects($1)))`, u.AccountID, keys).Scan(&ids)
	if err != nil {
		return err
	}
	if len(ids) != len(keys) {
		return httpapi.Fail(404, "The project was not found.")
	}
	return s.peoplePage(w, r, u, true, byName+` AND u.account_id IN (SELECT assignable_users(p.id,$1) FROM projects p
		WHERE p.id=ANY($6) AND p.archived_at IS NULL AND p.id IN (SELECT visible_projects($1)))`, q.Get("query"), q.Get("accountId"), ids)
}

func (s *Service) byPermission(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := r.URL.Query()
	if q.Has("projectKey") && q.Has("issueKey") {
		return httpapi.Fail(400, "Choose one context.")
	}
	project, issue, err := s.mentionPlace(r, u)
	if err != nil {
		return err
	}
	keys := strings.Split(q.Get("permissions"), ",")
	var adminKeys []string
	for _, key := range keys {
		p := access.Permission(key)
		if p.Allows(true, nil) {
			adminKeys = append(adminKeys, key)
		}
		if p.Name() == "" || p.Global() {
			return httpapi.Fail(400, "Choose known project permissions.")
		}
	}
	var may bool
	admin := func(project string) string {
		return `(EXISTS(SELECT 1 FROM users WHERE account_id=$1 AND active AND administrator)
        OR EXISTS(SELECT 1 FROM project_permissions WHERE project_id=` + project + ` AND account_id=$1 AND permission='ADMINISTER_PROJECTS'))`
	}
	if err := s.DB.QueryRow(r.Context(), "SELECT "+admin("$2")+" AND $2 IN (SELECT visible_projects($1))", u.AccountID, project).Scan(&may); err != nil {
		return err
	}
	if !may {
		return access.Forbidden
	}
	return s.peoplePage(w, r, u, true, byName+" AND "+admin("$6")+`
		AND $6 IN (SELECT visible_projects($1)) AND u.account_id IN (SELECT project_viewers($6))
		AND ($7::bigint=0 OR EXISTS (SELECT 1 FROM issues i WHERE i.id=$7 AND i.project_id=$6 AND `+access.VisibleIssue("i", "$1")+" AND "+access.VisibleIssue("i", "u.account_id")+`))
		AND ($8::text[] <@ ARRAY['BROWSE_PROJECTS'] OR EXISTS(SELECT 1 FROM projects p WHERE p.id=$6 AND p.archived_at IS NULL)
		AND NOT EXISTS(SELECT 1 FROM issues i WHERE i.id=$7 AND i.archived_at IS NOT NULL AND `+access.VisibleIssue("i", "$1")+`))
		AND NOT EXISTS (SELECT 1 FROM unnest($8::text[]) k WHERE NOT (u.administrator AND k=ANY(coalesce($9::text[],'{}')))
		AND k NOT IN (SELECT permission FROM project_permissions WHERE project_id=$6 AND account_id=u.account_id
		UNION SELECT permission FROM issue_permissions WHERE issue_id=$7 AND project_id=$6 AND account_id=u.account_id))`, q.Get("query"), q.Get("accountId"), project, issue, keys, adminKeys)
}

func (s *Service) byQuery(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := r.URL.Query()
	start, size, err := httpapi.Page(q, 100, 1000)
	if err != nil {
		return err
	}
	parts := strings.Fields(strings.ToLower(q.Get("query")))
	if len(parts) != 4 || parts[0] != "is" || parts[2] != "of" || parts[1] != "reporter" && parts[1] != "assignee" {
		return httpapi.Fail(400, "Use is reporter of PROJECT or is assignee of PROJECT.")
	}
	project, err := s.Projects.Find(r.Context(), u, strings.ToUpper(parts[3]))
	if err != nil {
		return err
	}
	column := "i.reporter_account_id"
	if parts[1] == "assignee" {
		column = "i.assignee_account_id"
	}
	found, err := s.list(r.Context(), u, " AND u.active AND u.account_id IN (SELECT "+column+" FROM issues i WHERE i.project_id=$2 AND "+access.VisibleIssue("i", "$1")+" AND "+access.Listed("i")+") ORDER BY lower(u.display_name),u.account_id LIMIT 1000", project.ID)
	if err != nil {
		return err
	}
	values := []api.User{}
	for _, person := range httpapi.Slice(found, start, size) {
		values = append(values, person.API(s.Auth.Origin(r), u))
	}
	total := int64(len(found))
	self, next, last := httpapi.PageLinks(r, s.Auth.Origin(r), start, size, len(values), total)
	httpapi.JSON(w, 200, api.PageBeanUser{Self: self, NextPage: next, IsLast: last, StartAt: &start, MaxResults: &size, Total: &total, Values: &values})
	return nil
}

func (s *Service) preference(w http.ResponseWriter, r *http.Request, u auth.User) error {
	locale := strings.HasSuffix(r.URL.Path, "/locale")
	key := r.URL.Query().Get("key")
	if !locale && key != "jira.user.locale" && key != "autoWatch" && key != "jira.user.timezone" {
		return httpapi.Fail(400, "Choose jira.user.locale, jira.user.timezone or autoWatch.")
	}
	if r.Method == "GET" {
		if key == "jira.user.timezone" && !locale {
			httpapi.JSON(w, 200, u.TimeZone)
			return nil
		}
		var language, watch string
		if err := s.DB.QueryRow(r.Context(), "SELECT coalesce(language,'en'),auto_watch::text FROM users WHERE account_id=$1", u.AccountID).Scan(&language, &watch); err != nil {
			return err
		}
		if locale {
			httpapi.JSON(w, 200, api.Locale{Locale: &language})
		} else if key == "autoWatch" {
			httpapi.JSON(w, 200, watch)
		} else {
			httpapi.JSON(w, 200, language)
		}
		return nil
	}
	var value string
	if r.Method == "PUT" {
		var err error
		if strings.HasPrefix(r.Header.Get("Content-Type"), "text/plain") {
			var b []byte
			b, err = io.ReadAll(http.MaxBytesReader(w, r.Body, 128))
			value = string(b)
		} else {
			value, err = httpapi.Read[string](w, r)
		}
		if err != nil || len(value) > 128 || strings.ContainsRune(value, 0) {
			return httpapi.Fail(400, "Send a short preference value.")
		}
		if key == "jira.user.locale" && !mail.Known(value) || key == "autoWatch" && value != "true" && value != "false" {
			return httpapi.Fail(400, "Choose a supported language or true or false for automatic watching.")
		}
	}
	if key == "jira.user.timezone" {
		if r.Method == "DELETE" {
			value = "UTC"
		}
		if _, ok := notifications.Zone(value); !ok {
			return httpapi.Fail(400, "Choose a known time zone.")
		}
		err := pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
			if _, err := tx.Exec(r.Context(), "UPDATE users SET time_zone=$2 WHERE account_id=$1", u.AccountID, value); err != nil {
				return err
			}
			return notifications.RecheckMail(r.Context(), tx, u.AccountID)
		})
		if err != nil {
			return err
		}
		w.WriteHeader(204)
		return nil
	}
	sql := "UPDATE users SET language=nullif($2::text,'') WHERE account_id=$1"
	if key == "autoWatch" {
		sql = "UPDATE users SET auto_watch=($2::text<>'false') WHERE account_id=$1"
	}
	if _, err := s.DB.Exec(r.Context(), sql, u.AccountID, value); err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}
