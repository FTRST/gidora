package server

import (
	"fmt"
	"strings"
	"testing"
)

const ruleFields = "/rest/gidora/1/project/DEMO/rule-fields"

func TestRuleFields(t *testing.T) {
	t.Parallel()
	r := newRuleSite(t)
	shop := newShop(r.ada)
	choice, text, hidden, gone, elsewhere := addField(r.ada, "select"), addField(r.ada, "textarea"), addField(r.ada, "float"), addField(r.ada, "textfield"), addField(r.ada, "textfield")
	// Everyone else has the usual choices, and DEMO has its own. SHOP's are nobody's business.
	_, red, _ := addContext(r.ada, choice, "Ours", projectID(r.ada, "DEMO"))
	context := contextsOf(choice) + "/" + strings.TrimPrefix(choice, "customfield_")
	r.ada.want(200, "POST", context+"/option", `{"options":[{"value":"Hidden plan"}]}`)
	r.ada.want(204, "PUT", contextsOf(elsewhere)+"/"+strings.TrimPrefix(elsewhere, "customfield_")+"/project", `{"projectIds":["`+shop+`"]}`)

	version := r.ada.want(200, "GET", "/rest/gidora/1/screens", "").at("version")
	item := func(key string, edit bool) string {
		return fmt.Sprintf(`{"key":%q,"create":true,"edit":%t,"page":true,"required":false}`, key, edit)
	}
	r.ada.want(204, "POST", "/rest/gidora/1/screens", fmt.Sprintf(`{"action":"update","version":%v,"id":"1","fields":[%s]}`, version,
		strings.Join([]string{item("assignee", true), item("labels", true), item("duedate", false), item(choice, true), item(text, true), item(hidden, false), item(gone, true), item(elsewhere, true)}, ",")))
	r.ada.want(200, "POST", fieldPath+"/"+gone+"/trash", "")

	// Mei administers the project, but not the server.
	got := r.mei.want(200, "GET", ruleFields, "")
	var keys []string
	for n := range got.body.([]any) {
		keys = append(keys, got.at(n, "id").(string))
	}
	equal(t, "fields", strings.Join(keys, " "), strings.Join([]string{"summary", "labels", choice, text}, " "))
	equal(t, "kind", got.at(1, "kind"), "labels")
	equal(t, "name of a built-in field", got.at(1, "name"), nil)
	equal(t, "name", got.at(2, "name"), "Extra")
	equal(t, "kind of a custom field", got.at(2, "kind"), "select")
	equal(t, "choices", len(got.at(2, "options").([]any)), 2)
	equal(t, "choice", got.at(2, "options", 0, "id"), red)
	equal(t, "text has none", got.at(3, "options"), nil)
	if all := fmt.Sprint(got.body); strings.Contains(all, "Hidden plan") {
		t.Errorf("choices of other projects are in %s", all)
	}

	// Each of them can be saved.
	for _, action := range []string{updateField("summary", "append", "x"), updateField("labels", "append", "x"), updateField(choice, "replace", red), updateField(text, "append", "x")} {
		r.rule(r.mei, "created", "", action)
	}

	r.anonymous().want(401, "GET", ruleFields, "")
	r.noam.want(404, "GET", ruleFields, "")
	r.mei.want(404, "GET", "/rest/gidora/1/project/SHOP/rule-fields", "")
	r.ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+r.noamID, "")
	r.noam.want(403, "GET", ruleFields, "")
}
