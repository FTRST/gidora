package server

import (
	"fmt"
	"strings"
	"testing"
)

func TestSearchCustomFields(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	for n, kind := range []string{"textfield", "textarea", "float", "datepicker", "select", "multiselect", "userpicker", "multiuserpicker"} {
		name := []string{"Short note", "Notes", "Cost", "Deadline", "Colour", "Colours", "Contact", "Reviewers"}[n]
		id := ada.want(201, "POST", fieldPath, fmt.Sprintf(`{"name":%q,"type":%q}`, name, fieldType+kind)).at("id").(string)
		if strings.HasSuffix(kind, "select") {
			ada.want(200, "POST", fieldPath+"/"+id+"/context/"+strings.TrimPrefix(id, "customfield_")+"/option", `{"options":[{"value":"Red"},{"value":"Blue"},{"value":"Green"}]}`)
		}
	}
	for _, title := range []string{"One", "Two", "Three", "Four", "Five"} {
		mei.want(201, "POST", issuePath, newIssueBody(title))
	}
	mei.want(204, "PUT", issuePath+"/DEMO-1", fmt.Sprintf(`{"fields":{
 "customfield_10001":"Alpha bravo","customfield_10002":{"type":"doc","version":1,"content":[{"type":"paragraph","content":[{"type":"text","text":"Hello world"}]}]},
 "customfield_10003":10.5,"customfield_10004":"2028-02-29","customfield_10005":{"value":"Red"},
 "customfield_10006":[{"value":"Blue"},{"value":"Red"}],"customfield_10007":{"accountId":%q},"customfield_10008":[{"accountId":%q}]}}`, s.mei, s.mei))
	mei.want(204, "PUT", issuePath+"/DEMO-2", `{"fields":{"customfield_10003":-2,"customfield_10005":{"value":"Blue"}}}`)
	mei.want(204, "PUT", issuePath+"/DEMO-3", `{"fields":{"customfield_10003":10.5}}`)
	opts := fieldPath + "/customfield_10005/context/10005/option"
	ada.want(204, "PUT", opts+"/move", `{"customFieldOptionIds":["10002"],"position":"First"}`)
	ada.want(200, "PUT", opts, `{"options":[{"id":"10001","disabled":true}]}`)
	for q, n := range map[string]int{
		`"SHORT NOTE" ~ bravo`: 1, `cf[10001] !~ alp`: 1, "Notes ~ WORLD": 1, "Notes !~ world": 0,
		"Cost > 2": 2, "Cost IN (-2,10.50)": 3, "Cost NOT IN (-2)": 2, "Cost IS EMPTY": 2,
		"NOT (Cost < 0 OR Cost = 1)": 2, "Cost = 1.05e1": 2, "Cost < 10.5000000000000001": 3,
		"Deadline IN (2028-02-29,-1d)": 1, "Colour = red": 1,
		`Deadline = "2028/02/29 16:00"`: 1, "Deadline >= 2028-02-29": 1, "Deadline IS NOT NULL": 1,
		"Colour = 10001": 1, "Colours IN (red,BLUE)": 1, "Colours != red": 0, "Colours NOT IN (green)": 1,
		"Contact = currentUser()": 1, `Reviewers IN ("mei tanaka",currentUser())`: 1,
	} {
		equal(t, q, mei.want(200, "POST", countPath, searchBody(q)).at("count"), float64(n))
	}
	for _, q := range []string{"Cost > 0 OR Cost IS EMPTY", "NOT Colours IS EMPTY", "Notes ~ hello ORDER BY Cost"} {
		equal(t, q, noam.want(200, "POST", countPath, searchBody(q)).at("count"), float64(0))
		equal(t, q, len(noam.want(200, "POST", searchPath, searchBody(q)).at("issues").([]any)), 0)
	}
	mei.want(200, "POST", parsePath+"?validation=none", `{"queries":["Colour = missing"]}`)
	warning := mei.want(200, "POST", parsePath+"?validation=warn", `{"queries":["Colour = missing"]}`)
	if !strings.Contains(warning.at("queries", 0, "warnings", 0).(string), "line 1, column 10") {
		t.Fatal(warning.body)
	}
	mei.want(400, "POST", parsePath, `{"queries":["Colour = missing"]}`)
	for _, q := range []string{"customfield_10003 = 2", "Cost = NaN", "Cost IN (2,bad)", "Deadline = 2027-02-29", "Colour = missing", "Colours > Red", "Contact ~ mei", `Contact = "Noam Levy"`, "Cost = currentUser()", "Notes = hello", "ORDER BY Notes", "ORDER BY Colours", "ORDER BY Reviewers"} {
		mei.want(400, "POST", searchPath, searchBody(q))
	}
	for q, order := range map[string]string{"ORDER BY Cost": "23154", "ORDER BY Cost DESC": "31254", "ORDER BY Colour": "21543", "ORDER BY Deadline, Contact, cf[10001]": "15432"} {
		token := ""
		for i, key := range order {
			got := mei.want(200, "POST", searchPath, fmt.Sprintf(`{"jql":%q,"nextPageToken":%q,"maxResults":1,"fields":["customfield_10003"]}`, q, token))
			equal(t, q, got.at("issues", 0, "key"), "DEMO-"+string(key))
			if i+1 < len(order) {
				token = got.at("nextPageToken").(string)
			}
		}
	}
}

func TestSearchFieldNames(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	first := addField(ada, "float")
	second := addField(ada, "float")
	msg := mei.want(400, "POST", countPath, searchBody("extra = 1")).at("errorMessages", 0).(string)
	if !strings.Contains(msg, "cf[10001]") || !strings.Contains(msg, "cf[10002]") {
		t.Fatal(msg)
	}
	ada.want(200, "POST", fieldPath+"/"+second+"/trash", "")
	for _, q := range []string{"cf[10002] = 1", "CF[99999] = 1"} {
		if !strings.Contains(mei.want(400, "POST", countPath, searchBody(q)).at("errorMessages", 0).(string), "unknown field") {
			t.Fatal(q)
		}
	}
	got := mei.want(200, "POST", parsePath, `{"queries":["extra = 1","ORDER BY CF[10001]"]}`)
	equal(t, "canonical field", got.at("queries", 0, "structure", "where", "field", "name"), "cf[10001]")
	equal(t, "canonical sort", got.at("queries", 1, "structure", "orderBy", "fields", 0, "field", "name"), "cf[10001]")
	mei.want(200, "POST", filterPath, `{"name":"Mine","jql":"Extra >= 1 ORDER BY cf[10001]"}`)
	mei.want(400, "POST", filterPath, `{"name":"Invalid","jql":"Extra ~ hi"}`)
	ada.want(204, "PUT", fieldPath+"/"+first, `{"name":"Summary"}`)
	mei.want(200, "POST", countPath, searchBody("summary ~ hello AND cf[10001] > 1"))
}
