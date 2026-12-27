package issues

import (
	"net/http"

	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
)

// readOnlyFields are the fields of an issue that nobody sets directly.
var readOnlyFields = []struct{ key, name, kind string }{
	{"status", "Status", "status"},
	{"resolution", "Resolution", "resolution"},
	{"created", "Created", "datetime"},
	{"updated", "Updated", "datetime"},
	{"watches", "Watchers", "watches"},
	{"timeoriginalestimate", "Original estimate", "number"},
	{"timeestimate", "Remaining estimate", "number"},
	{"timespent", "Time spent", "number"},
	{"votes", "Votes", "votes"},
	{"sprint", "Sprint", "sprint"},
	{"closedSprints", "Closed sprints", "sprints"},
	{"attachment", "Attachments", "array"},
	{"issuelinks", "Linked issues", "array"},
	{"subtasks", "Sub-tasks", "array"},
}

// fields lists every field that an issue has.
func (s *Service) fields(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	out := SystemFields(s.Auth.Origin(r))
	all, err := fields.List(r.Context(), s.DB, nil)
	if err != nil {
		return err
	}
	for _, f := range all {
		out = append(out, f.Details())
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

func SystemFields(origin string) []api.FieldDetails {
	var out []api.FieldDetails
	add := func(key, name *string, schema *api.JsonTypeBean) {
		navigable := true
		out = append(out, api.FieldDetails{Id: key, Key: key, Name: name, Custom: new(bool), Navigable: &navigable, Schema: schema})
	}
	// Administrators can set every field that can be set.
	for _, f := range fieldInfo(origin, auth.User{Administrator: true}) {
		add(f.Key, f.Name, f.Schema)
	}
	add(new("security"), new("Security level"), &api.JsonTypeBean{Type: new("securitylevel"), System: new("security")})
	for _, f := range readOnlyFields {
		schema := api.JsonTypeBean{Type: &f.kind, System: &f.key}
		if f.kind == "array" {
			schema.Items = &f.key
		}
		add(&f.key, &f.name, &schema)
	}
	return out
}

// labels lists the labels of the issues that u can see, and no others: a label
// can say a lot about a project.
func (s *Service) labels(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := r.URL.Query()
	startAt, maxResults, err := httpapi.Page(q, 1000, 1000)
	if err != nil {
		return err
	}
	// Collecting the labels is what takes time, so both answers come from once.
	var query = `WITH l AS MATERIALIZED (SELECT DISTINCT unnest(i.labels) AS label FROM issues i
		WHERE ` + access.VisibleIssue("i", "$1") + ` AND ` + access.Listed("i") + `), found AS (SELECT label FROM l WHERE strpos(lower(label), lower($2)) > 0)
		SELECT (SELECT count(*) FROM found), ARRAY(SELECT label FROM found ORDER BY lower(label), label LIMIT $3 OFFSET $4)`
	var total int64
	var values []string
	if err := s.DB.QueryRow(r.Context(), query, u.AccountID, q.Get("query"), maxResults, startAt).Scan(&total, &values); err != nil {
		return err
	}
	self, next, last := httpapi.PageLinks(r, s.Auth.Origin(r), startAt, maxResults, len(values), total)
	httpapi.JSON(w, http.StatusOK, api.PageBeanString{
		Self: self, NextPage: next, IsLast: last, StartAt: &startAt, MaxResults: &maxResults, Total: &total, Values: &values,
	})
	return nil
}
