package server

import (
	"fmt"
	"strings"
	"testing"
)

func TestFilterColumns(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	ada, mei := s.signIn("ada@example.com"), s.signIn("mei@example.com")
	field := addField(ada, "float")
	id := mei.want(200, "POST", filterPath, `{"name":"Mine","jql":"type = Bug"}`).at("id").(string)
	path := filterPath + "/" + id + "/columns"
	read := func() string {
		t.Helper()
		var ids []string
		for _, column := range mei.want(200, "GET", path, "").body.([]any) {
			ids = append(ids, column.(map[string]any)["value"].(string))
		}
		return strings.Join(ids, " ")
	}
	body := fmt.Sprintf(`{"columns":["duedate","issuekey",%q,"summary"]}`, field)

	mei.want(404, "GET", path, "")
	mei.want(200, "PUT", path, body)
	equal(t, "columns", read(), "duedate issuekey "+field+" summary")
	got := mei.want(200, "GET", path, "")
	equal(t, "built-in label", got.at(0, "label"), "Due date")
	equal(t, "key label", got.at(1, "label"), "Key")
	equal(t, "custom label", got.at(2, "label"), "Extra")

	// Other changes to the filter leave its columns alone.
	mei.want(200, "PUT", filterPath+"/"+id, `{"name":"Renamed","jql":"type = Task"}`)
	mei.want(200, "PUT", filterPath+"/"+id+"/favourite", "")
	equal(t, "columns after a rename", read(), "duedate issuekey "+field+" summary")

	// Someone else's private filter answers like a missing one, also for administrators.
	s.anonymous().want(401, "GET", path, "")
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		theirs := ada.want(400, method, path, body)
		for _, missing := range []string{"0", "x", "99999999999999999999"} {
			equal(t, method+" "+missing, fmt.Sprint(ada.want(400, method, filterPath+"/"+missing+"/columns", body).body), fmt.Sprint(theirs.body))
		}
	}

	ten := `"project","issuetype","description","priority","assignee","labels","duedate","reporter","status","resolution"`
	for _, bad := range []string{
		`{"columns":["nothing"]}`, `{"columns":[""]}`, `{"columns":[null]}`, `{"columns":["customfield_99999"]}`, `{"columns":["Due date"]}`,
		`{"columns":["status","status"]}`, `{"columns":["issuekey","issuekey"]}`, `{"columns":[` + ten + `,"created"]}`,
		`{"columns":"status"}`, `{`,
	} {
		mei.want(400, "PUT", path, bad)
	}
	equal(t, "columns after refusals", read(), "duedate issuekey "+field+" summary")

	// A column hides with its field and comes back with it.
	ada.want(200, "POST", fieldPath+"/"+field+"/trash", "")
	equal(t, "columns without the field", read(), "duedate issuekey summary")
	mei.want(400, "PUT", path, body)
	ada.want(200, "POST", fieldPath+"/"+field+"/restore", "")
	equal(t, "columns with the field", read(), "duedate issuekey "+field+" summary")
	ada.want(200, "POST", fieldPath+"/"+field+"/trash", "")
	ada.want(303, "DELETE", fieldPath+"/"+field, "")
	equal(t, "columns after deleting the field", read(), "duedate issuekey summary")

	mei.want(200, "PUT", path, `{"columns":["issuekey","summary",`+ten+`]}`)
	equal(t, "most columns", len(strings.Fields(read())), 12)
	for _, none := range []string{`{"columns":[]}`, `{}`} {
		mei.want(200, "PUT", path, `{"columns":["status"]}`)
		mei.want(200, "PUT", path, none)
		equal(t, "no columns", read(), "")
	}
	mei.want(204, "DELETE", path, "")
	mei.want(404, "GET", path, "")
	mei.want(204, "DELETE", path, "")
}

// Every field that the list calls navigable can be a column, as documented.
func TestNavigableFieldsAreColumns(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	mei := s.signIn("mei@example.com")
	path := filterPath + "/" + mei.want(200, "POST", filterPath, `{"name":"Mine"}`).at("id").(string) + "/columns"
	for _, field := range mei.want(200, "GET", fieldPath, "").body.([]any) {
		f := field.(map[string]any)
		if f["navigable"] == true {
			mei.want(200, "PUT", path, fmt.Sprintf(`{"columns":[%q]}`, f["id"]))
			equal(t, "column", mei.want(200, "GET", path, "").at(0, "value"), f["id"])
		}
	}
}
