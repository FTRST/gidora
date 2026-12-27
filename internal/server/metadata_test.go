package server

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

const restPath = "/rest/api/3"

// texts returns the value at key of each entry of a list.
func (r reply) texts(list any, key string) string {
	r.t.Helper()
	var out []string
	for _, entry := range list.([]any) {
		out = append(out, fmt.Sprint(entry.(map[string]any)[key]))
	}
	return strings.Join(out, ", ")
}

func TestMetadataLists(t *testing.T) {
	t.Parallel()
	s, _, mei, noam, _ := newIssueSite(t)
	equal(t, "types without a project", len(noam.want(200, "GET", restPath+"/issuetype", "").body.([]any)), 0)
	for path, want := range map[string]string{
		"/issuetype":      "Task, Bug, Story, Epic, Sub-task",
		"/status":         "To Do, In Progress, Done",
		"/statuscategory": "To Do, In Progress, Done",
	} {
		got := mei.want(200, "GET", restPath+path, "")
		equal(t, path, got.texts(got.body, "name"), want)
		s.anonymous().want(401, "GET", restPath+path, "")
	}
	equal(t, "category of a status", mei.want(200, "GET", restPath+"/status", "").at(1, "statusCategory", "key"), "indeterminate")

	names := func(path string) string {
		page := mei.want(200, "GET", restPath+path, "")
		return page.texts(page.at("values"), "name")
	}
	for path, want := range map[string]string{
		"/priority/search":                          "Highest, High, Medium, Low, Lowest",
		"/priority/search?id=2&id=4&id=99":          "High, Low",
		"/priority/search?priorityName=HIGH":        "Highest, High",
		"/priority/search?priorityName=%25":         "",
		"/priority/search?onlyDefault=true":         "Medium",
		"/priority/search?onlyDefault=true&id=1":    "",
		"/priority/search?startAt=1&maxResults=2":   "High, Medium",
		"/priority/search?startAt=9":                "",
		"/resolution/search":                        "Done",
		"/resolution/search?id=2":                   "",
		"/resolution/search?onlyDefault=true&id=1":  "Done",
		"/resolution/search?startAt=1&maxResults=1": "",
	} {
		equal(t, path, names(path), want)
	}
	page := mei.want(200, "GET", restPath+"/priority/search?maxResults=3", "")
	equal(t, "isLast", page.at("isLast"), false)
	equal(t, "total", page.at("total"), 5.0)
	next, _ := strings.CutPrefix(page.at("nextPage").(string), s.url+restPath)
	equal(t, "next page", names(next), "Low, Lowest")

	for _, path := range []string{"/priority/search", "/resolution/search"} {
		s.anonymous().want(401, "GET", restPath+path, "")
		for _, query := range []string{"startAt=-1", "maxResults=x", "onlyDefault=maybe"} {
			mei.want(400, "GET", restPath+path+"?"+query, "")
		}
	}
}

// The list of fields has to name exactly what issues have.
func TestFields(t *testing.T) {
	t.Parallel()
	s, _, mei, _, _ := newIssueSite(t)
	newTask(mei, "DEMO", "Epic", "")
	// Without a parent and an estimate, their fields are left out.
	newTask(mei, "DEMO", "Task", `,"parent":{"key":"DEMO-1"},"timetracking":{"originalEstimate":"1h"}`)
	issue := mei.want(200, "GET", issuePath+"/DEMO-2", "").at("fields").(map[string]any)
	list := mei.want(200, "GET", restPath+"/field", "")
	listed := strings.Split(list.texts(list.body, "id"), ", ")
	summary := slices.Index(listed, "summary")
	slices.Sort(listed)
	equal(t, "fields", strings.Join(listed, ", "), strings.Join(slices.Sorted(maps.Keys(issue)), ", "))
	equal(t, "name", list.at(summary, "name"), "Summary")
	equal(t, "schema", list.at(summary, "schema", "type"), "string")
	equal(t, "custom", list.at(summary, "custom"), false)
	s.anonymous().want(401, "GET", restPath+"/field", "")
}

func TestProjectStatuses(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	ada.want(200, "PUT", restPath+"/project/DEMO", `{"key":"SHOP"}`)
	for _, key := range []string{"SHOP", "DEMO"} { // also by its former key
		got := mei.want(200, "GET", restPath+"/project/"+key+"/statuses", "")
		equal(t, "types", got.texts(got.body, "name"), "Task, Bug, Story, Epic, Sub-task")
		equal(t, "statuses of Bug", got.texts(got.at(1, "statuses"), "name"), "To Do, In Progress, Done")
	}
	missing := noam.want(404, "GET", restPath+"/project/NOTHERE/statuses", "").at("errorMessages", 0)
	equal(t, "answer for a hidden project", noam.want(404, "GET", restPath+"/project/SHOP/statuses", "").at("errorMessages", 0), missing)
	s.anonymous().want(401, "GET", restPath+"/project/SHOP/statuses", "")
}

func TestLabels(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	ada.want(201, "POST", restPath+"/project", `{"key":"SECRET","name":"Secret"}`)
	add := func(project, labels string) {
		ada.want(201, "POST", issuePath, `{"fields":{"project":{"key":"`+project+`"},"issuetype":{"id":"1"},"summary":"x","labels":`+labels+`}}`)
	}
	add("DEMO", `["shop","Basket"]`)
	add("DEMO", `["shop","100%","a_b"]`)
	add("SECRET", `["merger","shop"]`)

	labels := func(c *client, query string) (string, any) {
		page := c.want(200, "GET", restPath+"/label?"+query, "")
		return strings.Trim(fmt.Sprint(page.at("values")), "[]"), page.at("total")
	}
	for _, tt := range []struct {
		who         string
		c           *client
		query, want string
		total       float64
	}{
		{"a member", mei, "query=shop", "shop", 1},
		{"a member", mei, "query=merger", "", 0},
		{"a member", mei, "query=BASK", "Basket", 1},
		{"a member", mei, "query=%25", "100%", 1},
		{"a member", mei, "query=_", "a_b", 1},
		{"an administrator", ada, "query=merger", "merger", 1},
		{"somebody else", noam, "", "", 0},
	} {
		got, total := labels(tt.c, tt.query)
		equal(t, "labels for "+tt.who+" with "+tt.query, got, tt.want)
		equal(t, "total for "+tt.who+" with "+tt.query, total, tt.total)
	}
	all, total := labels(mei, "")
	equal(t, "number of labels", total, 4.0)
	first, _ := labels(mei, "maxResults=2")
	second, _ := labels(mei, "maxResults=2&startAt=2")
	equal(t, "both pages", first+" "+second, all)

	mei.want(400, "GET", restPath+"/label?startAt=-1", "")
	s.anonymous().want(401, "GET", restPath+"/label", "")
	ada.want(204, "DELETE", restPath+"/project/DEMO", "")
	got, _ := labels(mei, "")
	equal(t, "labels of a project in the trash", got, "")
}

func TestCreateMetadataBadPage(t *testing.T) {
	t.Parallel()
	_, _, mei, _, _ := newIssueSite(t)
	mei.want(400, "GET", issuePath+"/createmeta/DEMO/issuetypes?startAt=-1", "")
	mei.want(400, "GET", issuePath+"/createmeta/DEMO/issuetypes/1?maxResults=-1", "")
}
