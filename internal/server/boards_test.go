package server

import (
	"fmt"
	"strings"
	"testing"
)

const boardPath = "/rest/agile/1.0/board"

func TestProjectBoards(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"SHOP","name":"Shop"}`)
	page := ada.want(200, "GET", boardPath+"?maxResults=1&orderBy=-name", "")
	equal(t, "total", page.at("total"), float64(2))
	equal(t, "last", page.at("isLast"), false)
	equal(t, "first", page.at("values", 0, "name"), "Shop")
	page = ada.want(200, "GET", boardPath+"?startAt=1&orderBy=-name", "")
	equal(t, "last", page.at("isLast"), true)
	id := fmt.Sprint(page.at("values", 0, "id"))
	one := boardPath + "/" + id
	cards := "/rest/software/1.0/board/" + id + "/issue"
	equal(t, "member", mei.want(200, "GET", boardPath, "").at("total"), float64(1))
	for _, query := range []string{"", "?projectKeyOrId=DEMO", "?includePrivate=true", "?projectLocation=DEMO"} {
		equal(t, "hidden", noam.want(200, "GET", boardPath+query, "").at("total"), float64(0))
	}
	for _, path := range []string{one, one + "/configuration", cards, cards + "?jql=x"} {
		s.anonymous().want(401, "GET", path, "")
		hidden := noam.want(404, "GET", path, "")
		missing := mei.want(404, "GET", strings.Replace(path, "/board/"+id, "/board/0", 1), "")
		equal(t, "private", hidden.at("errorMessages", 0), missing.at("errorMessages", 0))
	}
	for _, query := range []string{"?startAt=-1", "?maxResults=x", "?orderBy=id", "?filterId=x", "?includePrivate=yes"} {
		mei.want(400, "GET", boardPath+query, "")
	}
	equal(t, "other type", mei.want(200, "GET", boardPath+"?type=scrum", "").at("total"), float64(0))
	equal(t, "empty", mei.want(200, "GET", cards, "").at("isLast"), true)
	ada.want(200, "PUT", "/rest/api/3/project/DEMO", `{"key":"SHOW","name":"Showroom"}`)
	b := mei.want(200, "GET", one, "")
	equal(t, "name", b.at("name"), "Showroom")
	equal(t, "type", b.at("type"), "kanban")
	equal(t, "location", b.at("location", "projectKey"), "SHOW")
	for _, filter := range []string{"projectKeyOrId=DEMO", "projectLocation=DEMO", "projectKeyOrId=" + fmt.Sprint(b.at("location", "projectId")), "name=ROOM"} {
		got := mei.want(200, "GET", boardPath+"?"+filter, "")
		equal(t, "same board", got.at("values", 0, "id"), b.at("id"))
	}
	cfg := mei.want(200, "GET", one+"/configuration", "")
	for n, name := range []string{"To Do", "In Progress", "Done"} {
		equal(t, "column", cfg.at("columnConfig", "columns", n, "name"), name)
		equal(t, "status", cfg.at("columnConfig", "columns", n, "statuses", 0, "id"), fmt.Sprint(n+1))
	}
	ada.want(403, "DELETE", one, "") // the only one
	ada.want(400, "POST", boardPath, "{}")
	ada.want(204, "DELETE", "/rest/api/3/project/SHOW", "")
	ada.want(404, "GET", one, "")
}

func TestBoardCards(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, _ := newIssueSite(t)
	id := mei.want(200, "GET", boardPath, "").at("values", 0, "id")
	cards := fmt.Sprintf("/rest/software/1.0/board/%v/issue", id)
	for _, summary := range []string{"One", "Two", "Three"} {
		mei.want(201, "POST", issuePath, newIssueBody(summary))
	}
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"SHOP","name":"Shop"}`)
	ada.want(201, "POST", issuePath, strings.Replace(newIssueBody("Other"), "DEMO", "SHOP", 1))
	first := mei.want(200, "GET", cards+"?maxResults=2&fields=summary,assignee", "")
	equal(t, "last", first.at("isLast"), false)
	equal(t, "key", first.at("issues", 0, "key"), "DEMO-1")
	equal(t, "summary", first.at("issues", 1, "fields", "summary"), "Two")
	equal(t, "nobody", first.at("issues", 1, "fields", "assignee"), nil)
	equal(t, "fields", len(first.at("issues", 0, "fields").(map[string]any)), 2)
	next := cards + "?nextPageToken=" + first.at("nextPageToken").(string)
	noam.want(404, "GET", next, "")
	ada.want(204, "DELETE", issuePath+"/DEMO-1", "")
	last := ada.want(200, "GET", next, "")
	equal(t, "last", last.at("isLast"), true)
	equal(t, "remaining", len(last.at("issues").([]any)), 1)
	equal(t, "key", last.at("issues", 0, "key"), "DEMO-3")
	equal(t, "status", last.at("issues", 0, "fields", "status", "name"), "To Do")
	if _, ok := last.body.(map[string]any)["nextPageToken"]; ok {
		t.Error("last page has a token")
	}
	for _, query := range []string{"?startAt=1", "?maxResults=-1", "?maxResults=0", "?nextPageToken=x", "?nextPageToken=-2", "?nextPageToken=2147483648", "?jql=", "?jql=project%3DDEMO"} {
		mei.want(400, "GET", cards+query, "")
	}
}
