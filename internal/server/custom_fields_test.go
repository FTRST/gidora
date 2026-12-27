package server

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

const fieldPath = "/rest/api/3/field"
const fieldType = "com.atlassian.jira.plugin.system.customfieldtypes:"

func addField(c *client, kind string) string {
	return c.want(201, "POST", fieldPath, `{"name":"Extra","type":"`+fieldType+kind+`","description":"For testing"}`).at("id").(string)
}

func TestCustomFields(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, outsider := newIssueSite(t)
	const path = issuePath + "/DEMO-1"
	mei.want(403, "POST", fieldPath, `{}`)
	for _, kind := range []string{"textfield", "textarea", "float", "datepicker", "select", "multiselect", "userpicker", "multiuserpicker"} {
		id := addField(ada, kind)
		if strings.HasSuffix(kind, "select") {
			ctx := ada.want(200, "GET", fieldPath+"/"+id+"/context", "").at("values", 0, "id").(string)
			ada.want(200, "POST", fieldPath+"/"+id+"/context/"+ctx+"/option", `{"options":[{"value":"Red"},{"value":"Blue"}]}`)
		}
	}
	equal(t, "fields", ada.want(200, "GET", fieldPath+"/search?type=custom&maxResults=2", "").at("total"), float64(8))
	mei.want(201, "POST", issuePath, fmt.Sprintf(`{"fields":{"project":{"key":"DEMO"},"issuetype":{"name":"Task"},"summary":"Example",
 "customfield_10001":"text","customfield_10002":{"type":"doc","version":1,"content":[]},"customfield_10003":12345.6789012345,
 "customfield_10004":"2028-02-29","customfield_10005":{"value":"Red"},"customfield_10006":[{"value":"Blue"},{"value":"Red"}],
 "customfield_10007":{"accountId":%q},"customfield_10008":[{"accountId":%q}]}}`, s.mei, s.mei))
	noam.want(404, "GET", path, "")
	noam.want(404, "PUT", path, `{"fields":{"customfield_10001":"secret"}}`)
	noam.want(404, "GET", path+"/editmeta", "")
	got := mei.want(200, "GET", path+"?fields=*navigable,-customfield_10001", "")
	equal(t, "excluded", got.at("fields", "customfield_10001"), nil)
	equal(t, "doc", got.at("fields", "customfield_10002", "type"), "doc")
	equal(t, "decimal", got.at("fields", "customfield_10003"), 12345.6789012345)
	equal(t, "date", got.at("fields", "customfield_10004"), "2028-02-29")
	equal(t, "order", got.at("fields", "customfield_10006", 0, "value"), "Blue")
	equal(t, "account", got.at("fields", "customfield_10008", 0, "accountId"), s.mei)
	equal(t, "metadata", mei.want(200, "GET", path+"/editmeta", "").at("fields", "customfield_10006", "schema", "items"), "option")
	equal(t, "search", mei.want(200, "GET", "/rest/api/3/search/jql?fields=customfield_10001", "").at("issues", 0, "fields", "customfield_10001"), "text")
	for n, bad := range []string{fmt.Sprintf("%q", strings.Repeat("א", 256)), `"plain"`, "1234567890123456", `"2027-02-29"`, `{"value":"missing"}`, `[{"value":"Red"},{"value":"Red"}]`, `{"accountId":"` + outsider + `"}`, `[null]`, "null"} {
		key := fmt.Sprintf("customfield_%d", 10001+n)
		r := mei.want(400, "PUT", path, fmt.Sprintf(`{"fields":{"summary":"Lost",%q:%s}}`, key, bad))
		if r.at("errors", key) == nil {
			t.Errorf("no error for %s", key)
		}
	}
	mei.want(204, "PUT", path, `{"fields":{"customfield_10001":null,"customfield_10006":[]},"update":{"customfield_10003":[{"set":1e-7}]}}`)
	h := mei.want(200, "GET", path+"/changelog", "")
	equal(t, "one save", h.at("total"), float64(1))
	equal(t, "grouped", len(h.at("values", 0, "items").([]any)), 3)
	mei.want(204, "PUT", path, `{"fields":{"customfield_10001":"back"}}`)
	mei.want(204, "PUT", path, `{"fields":{"customfield_10001":""}}`)
	equal(t, "cleared", mei.want(200, "GET", path, "").at("fields", "customfield_10001"), nil)
	equal(t, "atomic", mei.want(200, "GET", path, "").at("fields", "summary"), "Example")
}

func TestCustomChoices(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	id := addField(ada, "select")
	f := fieldPath + "/" + id
	opts := f + "/context/10001/option"
	const path = issuePath + "/DEMO-1"
	ada.want(404, "GET", f+"/context/2/option", "")
	mei.want(403, "POST", opts, `{}`)
	ada.want(400, "POST", opts, `{"options":[{"value":"Red"},{"value":"RED"}]}`)
	red := ada.want(200, "POST", opts, `{"options":[{"value":"Red"}]}`).at("options", 0, "id").(string)
	mei.want(201, "POST", issuePath, newIssueBody("Example"))
	set := `{"fields":{"` + id + `":{"id":"` + red + `"}}}`
	mei.want(204, "PUT", path, set)
	ada.want(400, "DELETE", opts+"/"+red, "")
	ada.want(200, "PUT", opts, `{"options":[{"id":"`+red+`","value":"Ruby","disabled":true}]}`)
	equal(t, "old text", mei.want(200, "GET", path+"/changelog", "").at("values", 0, "items", 0, "toString"), "Red")
	equal(t, "disabled", mei.want(200, "GET", path, "").at("fields", id, "value"), "Ruby")
	ada.want(400, "DELETE", f, "")
	ada.want(200, "POST", f+"/trash", "")
	mei.want(400, "PUT", path, set)
	equal(t, "hidden history", mei.want(200, "GET", path+"/changelog", "").at("total"), float64(0))
	ada.want(200, "POST", f+"/restore", "")
	equal(t, "restored", mei.want(200, "GET", path, "").at("fields", id, "id"), red)
	mei.want(204, "PUT", path, `{"fields":{"`+id+`":null}}`)
	mei.want(400, "PUT", path, set)
	ada.want(204, "DELETE", opts+"/"+red, "")
	ada.want(200, "POST", f+"/trash", "")
	ada.want(303, "DELETE", f, "")
	ada.want(404, "POST", f+"/restore", "")
}

func TestConcurrentCustomFields(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	const path = issuePath + "/DEMO-1"
	mei.want(201, "POST", issuePath, newIssueBody("Example"))
	var wg sync.WaitGroup
	for _, c := range []*client{ada, mei} {
		id := addField(ada, "textfield")
		wg.Go(func() {
			if code, err := c.send("PUT", path, `{"fields":{"`+id+`":"kept"}}`); err != nil || code != 204 {
				t.Errorf("edit %v %v", code, err)
			}
		})
	}
	wg.Wait()
	got := mei.want(200, "GET", path, "")
	for _, id := range []string{"customfield_10001", "customfield_10002"} {
		equal(t, id, got.at("fields", id), "kept")
	}
}

func TestCustomFieldAdministration(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	s.anonymous().want(401, "POST", fieldPath, "{}")
	ada.want(400, "POST", fieldPath, `{"name":"Bad","type":"number"}`)
	ada.want(400, "POST", fieldPath, `{"name":" ","type":"`+fieldType+`select"}`)
	id := addField(ada, "select")
	f := fieldPath + "/" + id
	opts := f + "/context/10001/option"
	mei.want(403, "PUT", f, `{"name":"Oops"}`)
	ada.want(400, "PUT", f, `{"type":"`+fieldType+`float"}`)
	ada.want(204, "PUT", f, `{"name":"Colour","description":"Pick one"}`)
	result := ada.want(200, "GET", fieldPath+"/search?id="+id, "")
	equal(t, "description", result.at("values", 0, "description"), "Pick one")
	equal(t, "type", result.at("values", 0, "schema", "custom"), fieldType+"select")
	created := ada.want(200, "POST", opts, `{"options":[{"value":"Red"},{"value":"Blue"}]}`)
	blue := created.at("options", 1, "id").(string)
	ada.want(204, "PUT", opts+"/move", `{"customFieldOptionIds":["`+blue+`"],"position":"First"}`)
	equal(t, "reordered", ada.want(200, "GET", opts+"?maxResults=1", "").at("values", 0, "id"), blue)
	equal(t, "choice", mei.want(200, "GET", "/rest/api/3/customFieldOption/"+blue, "").at("value"), "Blue")
	meta := mei.want(200, "GET", issuePath+"/createmeta/DEMO/issuetypes/1?startAt=10", "")
	equal(t, "field", meta.at("fields", 0, "fieldId"), id)
	equal(t, "first", meta.at("fields", 0, "allowedValues", 0, "id"), blue)
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	path := issuePath + "/DEMO-1"
	edit := `{"fields":{"summary":"Two","` + id + `":{"value":"Blue"}}}`
	mei.want(204, "PUT", path, edit)
	ada.want(204, "PUT", f, `{"name":"Other"}`)
	h := mei.want(200, "GET", path+"/changelog", "")
	equal(t, "old name", h.at("values", 0, "items", 1, "field"), "Colour")
	equal(t, "id", h.at("values", 0, "items", 1, "fieldId"), id)
	ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+s.mei+"?role=Viewer", "")
	mei.want(403, "PUT", path, edit)
	ada.want(200, "POST", f+"/trash", "")
	equal(t, "mixed history", len(mei.want(200, "GET", path+"/changelog", "").at("values", 0, "items").([]any)), 1)
	ada.want(303, "DELETE", f, "")
	ada.want(404, "GET", "/rest/api/3/customFieldOption/"+blue, "")
}

func TestCustomChoiceDeletionDuringEdit(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	id := addField(ada, "select")
	f := fieldPath + "/" + id
	opts := f + "/context/10001/option"
	red := ada.want(200, "POST", opts, `{"options":[{"value":"Red"}]}`).at("options", 0, "id").(string)
	const path = issuePath + "/DEMO-1"
	set := `{"fields":{"` + id + `":{"id":"` + red + `"}}}`
	race := func(method, url string) (int, int) {
		t.Helper()
		var wg sync.WaitGroup
		var edit, admin int
		var e1, e2 error
		wg.Go(func() { edit, e1 = mei.send("PUT", path, set) })
		wg.Go(func() { admin, e2 = ada.send(method, url, "") })
		wg.Wait()
		if e1 != nil || e2 != nil {
			t.Fatalf("edit %v, admin %v", e1, e2)
		}
		return edit, admin
	}
	edit, remove := race("DELETE", opts+"/"+red)
	if !(edit == 204 && remove == 400 || edit == 400 && remove == 204) {
		t.Fatalf("edit %d, delete %d", edit, remove)
	}
	if remove == 204 {
		red = ada.want(200, "POST", opts, `{"options":[{"value":"Red"}]}`).at("options", 0, "id").(string)
		set = `{"fields":{"` + id + `":{"id":"` + red + `"}}}`
	}
	edit, trash := race("POST", f+"/trash")
	if trash != 200 || edit != 204 && edit != 400 {
		t.Fatalf("edit %d, trash %d", edit, trash)
	}
	edit, remove = race("DELETE", f)
	if edit != 400 || remove != 303 {
		t.Fatalf("edit %d, delete %d", edit, remove)
	}
}

func TestCustomFieldLimits(t *testing.T) {
	t.Parallel()
	s, ada, _, _, _ := newIssueSite(t)
	id := addField(ada, "select")
	opts := fieldPath + "/" + id + "/context/10001/option"
	values := make([]string, 1000)
	for n := range values {
		values[n] = fmt.Sprintf(`{"value":"Choice %d"}`, n)
	}
	ada.want(200, "POST", opts, `{"options":[`+strings.Join(values, ",")+`]}`)
	ada.want(400, "POST", opts, `{"options":[{"value":"Too many"}]}`)
	equal(t, "choices", ada.want(200, "GET", opts+"?startAt=999", "").at("values", 0, "value"), "Choice 999")
	if _, err := s.db.Exec(t.Context(), `INSERT INTO custom_fields(name,kind) SELECT 'Example','textfield' FROM generate_series(1,199)`); err != nil {
		t.Fatal(err)
	}
	ada.want(200, "POST", fieldPath+"/"+id+"/trash", "")
	ada.want(400, "POST", fieldPath, `{"name":"Extra","type":"`+fieldType+`select"}`)
	ada.want(303, "DELETE", fieldPath+"/"+id, "")
	addField(ada, "textfield")
}
