package server

import (
	"fmt"
	"strings"
	"testing"
)

func TestBulkIssueProperties(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	i1 := numericID(t, mei.want(201, "POST", issuePath, newIssueBody("One")).at("id"))
	i2 := numericID(t, mei.want(201, "POST", issuePath, newIssueBody("Two")).at("id"))
	i3 := numericID(t, mei.want(201, "POST", issuePath, newIssueBody("Three")).at("id"))
	// A security level that only the lead belongs to hides DEMO-3 from Mei.
	_, level := secureDemo(ada, `{"name":"Secret","members":[{"type":"projectLead"}]}`)
	ada.want(204, "PUT", issuePath+"/DEMO-3", `{"fields":{"security":{"id":"`+level+`"}}}`)
	listPath, multiPath := issuePath+"/properties", issuePath+"/properties/multi"
	keyPath := func(key string) string { return listPath + "/" + key }

	// bulkSetIssuesPropertiesList sets the same properties on every issue it can
	// change and skips hidden, missing and uneditable IDs.
	got := mei.want(303, "POST", listPath, `{"entitiesIds":`+jsonIDs(i1, i3, 999999)+`,"properties":{"a":1,"b":{"x":true}}}`)
	equal(t, "task", got.at("id"), "issue-properties")
	equal(t, "status", got.at("status"), "COMPLETE")
	equal(t, "progress", got.at("progress"), 100.0)
	list := mei.want(200, "GET", issueProperties, "")
	equal(t, "keys", list.texts(list.at("keys"), "key"), "a, b")
	second := mei.want(200, "GET", issuePath+"/DEMO-2/properties", "")
	equal(t, "second untouched", second.texts(second.at("keys"), "key"), "")
	mei.want(404, "GET", issuePath+"/DEMO-3/properties/a", "")
	ada.want(404, "GET", issuePath+"/DEMO-3/properties/a", "")
	noam.want(303, "POST", listPath, `{"entitiesIds":`+jsonIDs(i1)+`,"properties":{"z":1}}`)
	list = mei.want(200, "GET", issueProperties, "")
	equal(t, "hidden from Noam", list.texts(list.at("keys"), "key"), "a, b")
	ada.want(201, "PUT", issuePath+"/DEMO-3/properties/secret", `{"s":1}`)
	mei.want(303, "DELETE", keyPath("secret"), `{"entityIds":`+jsonIDs(i3)+`}`)
	equal(t, "hidden delete skipped", ada.want(200, "GET", issuePath+"/DEMO-3/properties/secret", "").at("value", "s"), 1.0)
	mei.want(303, "PUT", keyPath("hidden"), `{"filter":{"entityIds":`+jsonIDs(i3)+`},"value":1}`)
	ada.want(404, "GET", issuePath+"/DEMO-3/properties/hidden", "")

	ada.want(204, "PUT", demoMembers+"/"+s.mei+"?role=Viewer", "")
	mei.want(303, "POST", listPath, `{"entitiesIds":`+jsonIDs(i1)+`,"properties":{"v":1}}`)
	mei.want(303, "POST", multiPath, `{"issues":[{"issueID":`+fmt.Sprint(i1)+`,"properties":{"w":1}}]}`)
	mei.want(303, "DELETE", keyPath("a"), `{"entityIds":`+jsonIDs(i1)+`}`)
	mei.want(303, "PUT", keyPath("q"), `{"filter":{"entityIds":`+jsonIDs(i1)+`},"value":1}`)
	ada.want(204, "PUT", demoMembers+"/"+s.mei+"?role=Member", "")
	list = mei.want(200, "GET", issueProperties, "")
	equal(t, "viewer skipped", list.texts(list.at("keys"), "key"), "a, b")
	mei.want(200, "GET", issueProperties+"/a", "")

	for _, bad := range []string{
		`{"entitiesIds":[],"properties":{"a":1}}`,
		`{"properties":{"a":1}}`,
		`{"entitiesIds":` + jsonIDs(i1) + `,"properties":{}}`,
		`{"entitiesIds":` + jsonIDs(i1) + `}`,
		`{"entitiesIds":` + jsonIDs(i1) + `,"properties":{"` + strings.Repeat("k", 256) + `":1}}`,
		`{"entitiesIds":` + jsonIDs(i1) + `,"properties":{"a":null}}`,
		`{"entitiesIds":` + jsonIDs(i1) + `,"properties":{"a":1,"b":2,"c":3,"d":4,"e":5,"f":6,"g":7,"h":8,"i":9,"j":10,"k":11}}`,
		`{"entitiesIds":` + jsonIDs(i1, i1) + `,"properties":{"a":1}}`,
		`null`,
	} {
		mei.want(400, "POST", listPath, bad)
	}
	many := "[" + strings.TrimSuffix(strings.Repeat("1,", 10001), ",") + "]"
	mei.want(400, "POST", listPath, `{"entitiesIds":`+many+`,"properties":{"a":1}}`)

	// bulkSetIssuePropertiesByIssue takes the properties of each issue.
	got = mei.want(303, "POST", multiPath, `{"issues":[{"issueID":`+fmt.Sprint(i1)+`,"properties":{"c":1}},`+
		`{"issueID":`+fmt.Sprint(i2)+`,"properties":{"d":2}},{"issueID":999999,"properties":{"e":3}},`+
		`{"issueID":`+fmt.Sprint(i3)+`,"properties":{"f":4}}]}`)
	equal(t, "multi task", got.at("id"), "issue-properties-multi")
	equal(t, "c", mei.want(200, "GET", issueProperties+"/c", "").at("value"), 1.0)
	equal(t, "d", mei.want(200, "GET", issuePath+"/DEMO-2/properties/d", "").at("value"), 2.0)
	ada.want(404, "GET", issuePath+"/DEMO-3/properties/f", "")
	for _, bad := range []string{
		`{"issues":[]}`,
		`{}`,
		`{"issues":[{"issueID":` + fmt.Sprint(i1) + `,"properties":{}}]}`,
		`{"issues":[{"properties":{"a":1}}]}`,
		`{"issues":[{"issueID":0,"properties":{"a":1}}]}`,
		`{"issues":[{"issueID":` + fmt.Sprint(i1) + `,"properties":{"a":null}}]}`,
	} {
		mei.want(400, "POST", multiPath, bad)
	}
	var hundred []string
	for n := range 101 {
		hundred = append(hundred, fmt.Sprintf(`{"issueID":%d,"properties":{"a":1}}`, 999000+n))
	}
	mei.want(400, "POST", multiPath, `{"issues":[`+strings.Join(hundred, ",")+`]}`)

	// bulkDeleteIssueProperty removes the key from the issues named or matching.
	got = mei.want(303, "DELETE", keyPath("a"), `{"entityIds":`+jsonIDs(i1, 999999, i3)+`}`)
	equal(t, "delete task", got.at("id"), "a")
	mei.want(404, "GET", issueProperties+"/a", "")
	equal(t, "b kept", mei.want(200, "GET", issueProperties+"/b", "").at("value", "x"), true)
	mei.want(303, "PUT", keyPath("val"), `{"filter":{"entityIds":`+jsonIDs(i1, i2)+`},"value":{"n":1}}`)
	mei.want(303, "DELETE", keyPath("val"), `{"currentValue":{"n":2}}`)
	equal(t, "mismatch kept", mei.want(200, "GET", issueProperties+"/val", "").at("value", "n"), 1.0)
	mei.want(303, "DELETE", keyPath("val"), `{"currentValue":{"n":1}}`)
	mei.want(404, "GET", issueProperties+"/val", "")
	mei.want(404, "GET", issuePath+"/DEMO-2/properties/val", "")
	for _, bad := range []string{`{}`, `{"entityIds":[]}`, `{"entityIds":` + jsonIDs(i1, i1) + `}`, `null`} {
		mei.want(400, "DELETE", keyPath("b"), bad)
	}

	// bulkSetIssueProperty takes one value and a filter that must name issues or
	// a value to match.
	mei.want(303, "PUT", keyPath("k"), `{"filter":{"entityIds":`+jsonIDs(i1, i2)+`},"value":{"z":1}}`)
	equal(t, "i1 z", mei.want(200, "GET", issueProperties+"/k", "").at("value", "z"), 1.0)
	equal(t, "i2 z", mei.want(200, "GET", issuePath+"/DEMO-2/properties/k", "").at("value", "z"), 1.0)
	mei.want(303, "PUT", keyPath("k"), `{"filter":{"entityIds":`+jsonIDs(i1)+`},"value":{"z":2}}`)
	equal(t, "i1 z2", mei.want(200, "GET", issueProperties+"/k", "").at("value", "z"), 2.0)
	mei.want(303, "PUT", keyPath("k"), `{"filter":{"currentValue":{"z":1}},"value":{"z":3}}`)
	equal(t, "i2 z3", mei.want(200, "GET", issuePath+"/DEMO-2/properties/k", "").at("value", "z"), 3.0)
	equal(t, "i1 z2 kept", mei.want(200, "GET", issueProperties+"/k", "").at("value", "z"), 2.0)
	mei.want(303, "PUT", keyPath("k"), `{"filter":{"currentValue":{"z":2},"hasProperty":true},"value":{"z":4}}`)
	equal(t, "i1 z4", mei.want(200, "GET", issueProperties+"/k", "").at("value", "z"), 4.0)
	mei.want(303, "PUT", keyPath("fresh"), `{"filter":{"hasProperty":false},"value":true}`)
	equal(t, "fresh i1", mei.want(200, "GET", issueProperties+"/fresh", "").at("value"), true)
	equal(t, "fresh i2", mei.want(200, "GET", issuePath+"/DEMO-2/properties/fresh", "").at("value"), true)
	mei.want(303, "PUT", keyPath("fresh"), `{"filter":{"hasProperty":true},"value":false}`)
	equal(t, "replaced", mei.want(200, "GET", issueProperties+"/fresh", "").at("value"), false)
	ada.want(204, "PUT", demoMembers+"/"+s.mei+"?role=Viewer", "")
	mei.want(303, "PUT", keyPath("k"), `{"filter":{"entityIds":`+jsonIDs(i1)+`},"value":{"z":9}}`)
	ada.want(204, "PUT", demoMembers+"/"+s.mei+"?role=Member", "")
	equal(t, "viewer skipped here too", mei.want(200, "GET", issueProperties+"/k", "").at("value", "z"), 4.0)
	for _, bad := range []string{
		`{"filter":{"entityIds":` + jsonIDs(i1) + `},"value":1,"expression":"issue.key"}`,
		`{"value":1}`,
		`{"filter":{},"value":1}`,
		`{"filter":{"entityIds":[]},"value":1}`,
		`{"filter":{"currentValue":{"z":4},"hasProperty":false},"value":1}`,
		`{"filter":{"entityIds":` + jsonIDs(i1, i1) + `},"value":1}`,
		`{"filter":{"entityIds":` + jsonIDs(i1) + `},"value":null}`,
		`{"filter":{"entityIds":` + jsonIDs(i1) + `}}`,
		`null`,
	} {
		mei.want(400, "PUT", keyPath("k"), bad)
	}

	// A bulk change is all or none: one issue with 100 keys refuses the whole request.
	mei.want(201, "POST", issuePath, newIssueBody("Four"))
	four := issuePath + "/DEMO-4/properties"
	for n := range 100 {
		mei.want(201, "PUT", four+"/k"+fmt.Sprint(n), `1`)
	}
	mei.want(400, "POST", listPath, `{"entitiesIds":`+jsonIDs(numericID(t, mei.want(200, "GET", issuePath+"/DEMO-4", "").at("id")), i2)+`,"properties":{"over":1}}`)
	mei.want(404, "GET", issuePath+"/DEMO-2/properties/over", "")
	mei.want(400, "POST", multiPath, `{"issues":[{"issueID":`+fmt.Sprint(numericID(t, mei.want(200, "GET", issuePath+"/DEMO-4", "").at("id")))+`,"properties":{"over":1}},{"issueID":`+fmt.Sprint(i2)+`,"properties":{"other":2}}]}`)
	mei.want(404, "GET", issuePath+"/DEMO-2/properties/other", "")
}

func TestPropertyChangesAreQuiet(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	i1 := numericID(t, h.mei.want(201, "POST", issuePath, newIssueBody("One")).at("id"))
	addComment(h.mei, "DEMO-1", "Hello")
	before := stateOf(h.mei, "DEMO-1")
	h.hook("/props", "jira:issue_updated", "")

	h.mei.want(201, "PUT", issueProperties+"/example", `{"a":1}`)
	h.mei.want(200, "PUT", issueProperties+"/example", `{"a":2}`)
	h.mei.want(204, "DELETE", issueProperties+"/example", "")
	h.mei.want(303, "POST", issuePath+"/properties", `{"entitiesIds":`+jsonIDs(i1)+`,"properties":{"b":1}}`)
	h.mei.want(303, "POST", issuePath+"/properties/multi", `{"issues":[{"issueID":`+fmt.Sprint(i1)+`,"properties":{"c":2}}]}`)
	h.mei.want(303, "PUT", issuePath+"/properties/b", `{"filter":{"entityIds":`+jsonIDs(i1)+`},"value":3}`)
	h.mei.want(303, "DELETE", issuePath+"/properties/b", `{"entityIds":`+jsonIDs(i1)+`}`)

	equal(t, "waiting", h.waiting(), 0)
	equal(t, "deliveries", len(h.deliver()), 0)
	after := stateOf(h.mei, "DEMO-1")
	equal(t, "updated", after.updated, before.updated)
	equal(t, "history", after.history, before.history)
	equal(t, "inbox", after.inbox, before.inbox)
	// A real edit still reaches the hook.
	h.mei.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"summary":"Edited"}}`)
	if h.waiting() == 0 {
		t.Error("the hook didn't hear a real edit")
	}
}

func TestPropertyCascades(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	p := ada.planner()
	i1 := numericID(t, mei.want(201, "POST", issuePath, newIssueBody("One")).at("id"))
	c1 := numericID(t, addComment(mei, "DEMO-1", "First"))
	i2 := numericID(t, mei.want(201, "POST", issuePath, newIssueBody("Two")).at("id"))
	c2 := numericID(t, addComment(mei, "DEMO-2", "Second"))
	sid := p.create("Week 1")

	mei.want(201, "PUT", issueProperties+"/example", `{"a":1}`)
	mei.want(201, "PUT", "/rest/api/3/comment/"+fmt.Sprint(c1)+"/properties/example", `{"a":1}`)
	mei.want(201, "PUT", "/rest/api/3/comment/"+fmt.Sprint(c2)+"/properties/example", `{"a":1}`)
	mei.want(201, "PUT", issuePath+"/DEMO-2/properties/example", `{"a":1}`)
	ada.want(201, "PUT", projectProperties+"/example", `{"a":1}`)
	ada.want(201, "PUT", boardProperties(p.id)+"/example", `{"a":1}`)
	mei.want(201, "PUT", sprintProperties(sid)+"/example", `{"a":1}`)
	mei.want(201, "PUT", userProperties+"/example", `{"a":1}`)
	ada.want(201, "PUT", issueTypeProperties("1")+"/example", `{"a":1}`)

	// Deleting an issue removes its properties and its comments' properties.
	mei.want(204, "DELETE", issuePath+"/DEMO-1", "")
	equal(t, "issue rows", s.count("SELECT count(*) FROM issue_properties WHERE issue_id = "+fmt.Sprint(i1)), 0)
	equal(t, "comment rows", s.count("SELECT count(*) FROM comment_properties WHERE comment_id = "+fmt.Sprint(c1)), 0)
	equal(t, "other comment kept", mei.want(200, "GET", "/rest/api/3/comment/"+fmt.Sprint(c2)+"/properties/example", "").at("value", "a"), 1.0)
	equal(t, "other issue kept", mei.want(200, "GET", issuePath+"/DEMO-2/properties/example", "").at("value", "a"), 1.0)

	// Deleting a comment or a sprint removes its properties too.
	mei.want(204, "DELETE", issuePath+"/DEMO-2/comment/"+fmt.Sprint(c2), "")
	equal(t, "deleted comment rows", s.count("SELECT count(*) FROM comment_properties WHERE comment_id = "+fmt.Sprint(c2)), 0)
	mei.want(204, "DELETE", sprintPath+"/"+sid, "")
	equal(t, "deleted sprint rows", s.count("SELECT count(*) FROM sprint_properties WHERE sprint_id = "+sid), 0)

	// A project in the trash keeps its properties until it comes back or goes for good.
	other := p.create("Week 2")
	c3 := numericID(t, addComment(mei, "DEMO-2", "Third"))
	mei.want(201, "PUT", sprintProperties(other)+"/example", `{"a":1}`)
	mei.want(201, "PUT", "/rest/api/3/comment/"+fmt.Sprint(c3)+"/properties/example", `{"a":1}`)
	ada.want(204, "DELETE", projectPath+"/DEMO", "")
	ada.want(404, "GET", projectProperties, "")
	ada.want(404, "GET", issuePath+"/DEMO-2/properties", "")
	equal(t, "trash keeps project rows", s.count("SELECT count(*) FROM project_properties"), 1)
	equal(t, "trash keeps board rows", s.count("SELECT count(*) FROM board_properties"), 1)
	equal(t, "trash keeps sprint rows", s.count("SELECT count(*) FROM sprint_properties"), 1)
	equal(t, "trash keeps issue rows", s.count("SELECT count(*) FROM issue_properties WHERE issue_id = "+fmt.Sprint(i2)), 1)
	equal(t, "trash keeps comment rows", s.count("SELECT count(*) FROM comment_properties WHERE comment_id = "+fmt.Sprint(c3)), 1)

	id := s.trashed("DEMO")
	ada.want(200, "POST", restorePath(id), `{}`)
	equal(t, "restored project", mei.want(200, "GET", projectProperties+"/example", "").at("value", "a"), 1.0)
	equal(t, "restored issue", mei.want(200, "GET", issuePath+"/DEMO-2/properties/example", "").at("value", "a"), 1.0)
	equal(t, "restored comment", mei.want(200, "GET", "/rest/api/3/comment/"+fmt.Sprint(c3)+"/properties/example", "").at("value", "a"), 1.0)
	equal(t, "restored board", ada.want(200, "GET", boardProperties(p.id)+"/example", "").at("value", "a"), 1.0)
	equal(t, "restored sprint", mei.want(200, "GET", sprintProperties(other)+"/example", "").at("value", "a"), 1.0)

	// Deleting for good removes everything that belonged to the project.
	ada.want(204, "DELETE", projectPath+"/DEMO", "")
	id = s.trashed("DEMO")
	ada.want(204, "DELETE", projectPath+"/"+id+"?enableUndo=false", "")
	for _, table := range []string{"project_properties", "board_properties", "sprint_properties", "issue_properties", "comment_properties"} {
		equal(t, table, s.count("SELECT count(*) FROM "+table), 0)
	}
	equal(t, "user kept", s.count("SELECT count(*) FROM user_properties"), 1)
	equal(t, "type kept", s.count("SELECT count(*) FROM issue_type_properties"), 1)

	// Deleting an issue type removes its properties.
	kind := addType(ada, "Risk")
	ada.want(201, "PUT", issueTypeProperties(kind)+"/example", `{"a":1}`)
	ada.want(204, "DELETE", typePath+"/"+kind, "")
	equal(t, "type rows", s.count("SELECT count(*) FROM issue_type_properties WHERE type_id = "+kind), 0)
}

func TestPropertiesOfArchivedIssues(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	kept := numericID(t, mei.want(201, "POST", issuePath, newIssueBody("Kept")).at("id"))
	archived := numericID(t, mei.want(201, "POST", issuePath, newIssueBody("Archived")).at("id"))
	listPath, second := issuePath+"/properties", issuePath+"/DEMO-2/properties"
	mei.want(303, "POST", listPath, `{"entitiesIds":`+jsonIDs(kept, archived)+`,"properties":{"a":1}}`)
	ada.archive("DEMO-2")

	mei.want(409, "PUT", second+"/a", `2`)
	mei.want(409, "DELETE", second+"/a", "")
	mei.want(303, "POST", listPath, `{"entitiesIds":`+jsonIDs(kept, archived)+`,"properties":{"a":2,"b":2}}`)
	mei.want(303, "POST", listPath+"/multi", fmt.Sprintf(`{"issues":[{"issueID":%d,"properties":{"c":2}}]}`, archived))
	mei.want(303, "PUT", listPath+"/a", `{"filter":{"hasProperty":true},"value":3}`)
	equal(t, "other issue", mei.want(200, "GET", issueProperties+"/a", "").at("value"), 3.0)
	mei.want(303, "DELETE", listPath+"/a", `{"entityIds":`+jsonIDs(kept, archived)+`}`)
	mei.want(404, "GET", issueProperties+"/a", "")
	list := mei.want(200, "GET", second, "")
	equal(t, "keys of the archived issue", list.texts(list.at("keys"), "key"), "a")
	equal(t, "its value", mei.want(200, "GET", second+"/a", "").at("value"), 1.0)

	// Deleting the project for good takes the property along.
	ada.want(204, "DELETE", projectPath+"/DEMO?enableUndo=false", "")
	equal(t, "properties left", s.scalar("SELECT count(*) FROM issue_properties"), 0)
}

func TestBulkPropertyDetails(t *testing.T) {
	t.Parallel()
	_, _, mei, _, _ := newIssueSite(t)
	id := numericID(t, mei.want(201, "POST", issuePath, newIssueBody("One")).at("id"))
	listPath := issuePath + "/properties"

	// An issue that is named twice gets both, and the later value wins.
	mei.want(303, "POST", listPath+"/multi", fmt.Sprintf(`{"issues":[{"issueID":%d,"properties":{"a":1,"b":1}},{"issueID":%[1]d,"properties":{"b":2,"c":2}}]}`, id))
	for key, want := range map[string]float64{"a": 1, "b": 2, "c": 2} {
		equal(t, key, mei.want(200, "GET", issueProperties+"/"+key, "").at("value"), want)
	}

	// Values that are JSON but can't be stored are refused, also as a filter.
	for _, value := range []string{`"\ud800"`, `{"\udc00":1}`, `1e99999`} {
		mei.want(400, "PUT", issueProperties+"/bad", value)
		mei.want(400, "POST", listPath, `{"entitiesIds":`+jsonIDs(id)+`,"properties":{"bad":`+value+`}}`)
		mei.want(400, "PUT", listPath+"/bad", `{"filter":{"hasProperty":false},"value":`+value+`}`)
	}
	mei.want(400, "DELETE", listPath+"/a", `{"currentValue":"\ud800"}`)
	mei.want(400, "PUT", listPath+"/a", `{"filter":{"currentValue":"\ud800"},"value":1}`)

	// All or nothing: the last request would make it 101 properties.
	for start := 3; start < 100; start += 10 {
		var parts []string
		for n := start; n < min(start+10, 100); n++ {
			parts = append(parts, fmt.Sprintf(`"k%d":1`, n))
		}
		mei.want(303, "POST", listPath, `{"entitiesIds":`+jsonIDs(id)+`,"properties":{`+strings.Join(parts, ",")+`}}`)
	}
	if mei.want(400, "POST", listPath, `{"entitiesIds":`+jsonIDs(id)+`,"properties":{"a":9,"more":1}}`).at("errors", "propertyKey") == nil {
		t.Error("no error for the 101st property")
	}
	equal(t, "value after the refusal", mei.want(200, "GET", issueProperties+"/a", "").at("value"), 1.0)
	equal(t, "keys", len(mei.want(200, "GET", issueProperties, "").at("keys").([]any)), 100)
}
