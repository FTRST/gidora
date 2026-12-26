package server

import (
	"fmt"
	"strings"
	"testing"
)

func TestDateTimeFields(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, _ := newIssueSite(t)
	const path = issuePath + "/DEMO-1"
	id := addField(ada, "datetime")
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	set := func(value string) string { return fmt.Sprintf(`{"fields":{%q:%s}}`, id, value) }
	read := func() any { return mei.want(200, "GET", path+"?fields="+id, "").at("fields", id) }

	schema := mei.want(200, "GET", path+"/editmeta", "").at("fields", id, "schema").(map[string]any)
	equal(t, "type", schema["type"], "datetime")
	equal(t, "custom type", schema["custom"], fieldType+"datetime")
	for _, v := range [][2]string{
		{"2027-01-31T09:00:00.000+0000", "2027-01-31T09:00:00.000+0000"},
		{"2027-01-31T09:00:00Z", "2027-01-31T09:00:00.000+0000"},
		{"2027-01-31T09:00:00.5+01:00", "2027-01-31T08:00:00.500+0000"},
		{"2027-01-31T23:59:59.999999-0330", "2027-02-01T03:29:59.999+0000"},
		{"2028-02-29T00:00:00+0545", "2028-02-28T18:15:00.000+0000"},
		{"0001-01-01T00:00:00Z", "0001-01-01T00:00:00.000+0000"},
		{"9999-12-31T23:59:59.999Z", "9999-12-31T23:59:59.999+0000"},
	} {
		mei.want(204, "PUT", path, set(`"`+v[0]+`"`))
		equal(t, v[0], read(), v[1])
	}
	for _, bad := range []string{
		`"2027-01-31T09:00:00"`, `"2027-01-31T09:00:00.000"`, `"2027-01-31"`, `"2027-01-31 09:00:00Z"`, `"2027-01-31T09:00Z"`, `"2027-01-31T9:00:00Z"`,
		`"2027-02-29T09:00:00Z"`, `"2027-01-31T24:00:00Z"`, `"2027-01-31T09:00:60Z"`, `"2027-01-31T09:00:00+01"`, `"2027-01-31T09:00:00+0160"`, `"2027-01-31T09:00:00+2400"`, `"2027-01-31T09:00:00,5Z"`,
		`"0001-01-01T00:00:00+0100"`, `"9999-12-31T23:59:59-0100"`, `"10000-01-01T00:00:00Z"`, `"tomorrow"`, `""`, `"\u0000"`, `1798200000000`, `{}`, `["2027-01-31T09:00:00Z"]`,
	} {
		if mei.want(400, "PUT", path, set(bad)).at("errors", id) == nil {
			t.Errorf("no error for %s", bad)
		}
	}
	message := mei.want(400, "PUT", path, set(`"2027-01-31T09:00:00"`)).at("errors", id).(string)
	if !strings.Contains(message, "offset") {
		t.Error(message)
	}
	equal(t, "kept", read(), "9999-12-31T23:59:59.999+0000")

	// The same moment with another offset isn't a change.
	mei.want(204, "PUT", path, set(`"2027-01-31T09:00:00Z"`))
	total := mei.want(200, "GET", path+"/changelog", "").at("total").(float64)
	mei.want(204, "PUT", path, set(`"2027-01-31T10:00:00.000+0100"`))
	mei.want(204, "PUT", path, set(`null`))
	log := mei.want(200, "GET", path+"/changelog", "")
	equal(t, "changes", log.at("total"), total+1)
	last := []any{"values", int(total), "items", 0}
	for key, want := range map[string]any{"fieldId": id, "from": "2027-01-31T09:00:00.000+0000", "fromString": "2027-01-31 09:00:00 UTC", "to": nil, "toString": nil} {
		got := log.at(append(last, key)...)
		if got == "" {
			got = nil
		}
		equal(t, key, got, want)
	}
	equal(t, "cleared", read(), nil)

	mei.want(204, "PUT", path, set(`"2027-01-31T09:00:00Z"`))
	noam.want(404, "GET", path, "")
	noam.want(404, "PUT", path, set(`null`))
	noam.want(404, "GET", path+"/changelog", "")
	ada.want(200, "POST", fieldPath+"/"+id+"/trash", "")
	equal(t, "in the trash", read(), nil)
	mei.want(400, "PUT", path, set(`null`))
	mei.want(400, "POST", countPath, searchBody("Extra IS EMPTY"))
	ada.want(200, "POST", fieldPath+"/"+id+"/restore", "")
	equal(t, "restored", read(), "2027-01-31T09:00:00.000+0000")
	ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+mei.want(200, "GET", "/rest/api/3/myself", "").at("accountId").(string)+"?role=Viewer", "")
	mei.want(403, "PUT", path, set(`null`))
	ada.want(200, "POST", fieldPath+"/"+id+"/trash", "")
	ada.want(303, "DELETE", fieldPath+"/"+id, "")
}

func TestRequiredDateTimeField(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	id := addField(ada, "datetime")
	mei.want(201, "POST", issuePath, newIssueBody("Before"))
	version := ada.want(200, "GET", "/rest/gidora/1/screens", "").at("version")
	ada.want(204, "POST", "/rest/gidora/1/screens", fmt.Sprintf(`{"action":"update","version":%v,"id":"1","fields":[{"key":%q,"create":true,"edit":true,"page":true,"required":true}]}`, version, id))
	if mei.want(400, "POST", issuePath, newIssueBody("Without")).at("errors", id) == nil {
		t.Error("created without the required field")
	}
	mei.want(201, "POST", issuePath, fmt.Sprintf(`{"fields":{"project":{"key":"DEMO"},"issuetype":{"name":"Task"},"summary":"With",%q:"2027-01-31T09:00:00Z"}}`, id))
	for _, empty := range []string{"null", `""`} {
		mei.want(400, "PUT", issuePath+"/DEMO-2", fmt.Sprintf(`{"fields":{%q:%s}}`, id, empty))
	}
	mei.want(204, "PUT", issuePath+"/DEMO-2", `{"fields":{"summary":"Still there"}}`)
}

func TestSearchDateTimeFields(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	id := addField(ada, "datetime")
	for n, value := range []string{`"2027-01-31T14:30:00+0100"`, `"2027-01-31T13:30:00.001Z"`, `null`, `"2027-01-31T13:29:59.999Z"`, `"2027-02-01T00:00:00Z"`, `null`} {
		mei.want(201, "POST", issuePath, newIssueBody(fmt.Sprint(n)))
		mei.want(204, "PUT", fmt.Sprintf("%s/DEMO-%d", issuePath, n+1), fmt.Sprintf(`{"fields":{%q:%s}}`, id, value))
	}
	for q, n := range map[string]int{
		`Extra = "2027-01-31 13:30"`: 1, `Extra != "2027/01/31 13:30"`: 3, `Extra > "2027-01-31 13:30"`: 2, `Extra >= "2027-01-31 13:30"`: 3,
		`Extra < "2027-01-31 13:30"`: 1, `Extra <= "2027-01-31 13:30"`: 2, "Extra = 2027-01-31": 0, "Extra = 2027-02-01": 1, "Extra < 2027-02-01": 3,
		`Extra IN ("2027-01-31 13:30", 2027-02-01)`: 2, "Extra NOT IN (2027-02-01)": 3, "NOT Extra < 2027-02-01": 1,
		"Extra IS EMPTY": 2, "Extra IS NOT EMPTY": 4, "Extra = EMPTY": 2, "cf[10001] != NULL": 4,
	} {
		equal(t, q, mei.want(200, "POST", countPath, searchBody(q)).at("count"), float64(n))
		equal(t, "hidden: "+q, noam.want(200, "POST", countPath, searchBody(q)).at("count"), float64(0))
	}
	for _, q := range []string{"Extra ~ 2027", "Extra = soon", "Extra = 2027-02-29", `Extra = "2027-01-31T13:30:00Z"`, "Extra = 0000-01-01", "Extra = currentUser()", "Extra WAS 2027-01-31"} {
		mei.want(400, "POST", countPath, searchBody(q))
	}
	for q, order := range map[string]string{"ORDER BY Extra": "412563", "ORDER BY cf[10001] DESC": "521463"} {
		token := ""
		for i, number := range order {
			got := mei.want(200, "POST", searchPath, fmt.Sprintf(`{"jql":%q,"nextPageToken":%q,"maxResults":1,"fields":[%q]}`, q, token, id))
			equal(t, q, got.at("issues", 0, "key"), "DEMO-"+string(number))
			if i+1 < len(order) {
				token = got.at("nextPageToken").(string)
			}
		}
	}

	// Relative dates keep their time, unlike those of a calendar date.
	if _, err := s.db.Exec(t.Context(), `UPDATE custom_values SET moment = now() - interval '90 minutes' WHERE moment = '2027-02-01Z'`); err != nil {
		t.Fatal(err)
	}
	for q, n := range map[string]int{"Extra > -2h AND Extra < 0d": 1, "Extra > -1h AND Extra < 0d": 0, "Extra > -95m AND Extra < -85m": 1} {
		equal(t, q, mei.want(200, "POST", countPath, searchBody(q)).at("count"), float64(n))
	}
	for _, f := range mei.want(200, "GET", "/rest/api/3/jql/autocompletedata", "").at("visibleFieldNames").([]any) {
		if f := f.(map[string]any); f["cfid"] == "cf[10001]" {
			equal(t, "suggested", fmt.Sprintf("%v %v %v %v", f["types"], f["operators"], f["orderable"], f["auto"]), "[datetime] [= != in not in < <= > >= is is not] true false")
			return
		}
	}
	t.Error("the field isn't suggested")
}
