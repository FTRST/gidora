package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func assignTo(kind, account string) string {
	return fmt.Sprintf(`{"ruleKey":"system:change-assignee","parameters":{"type":%q,"accountId":%q}}`, kind, account)
}

func updateField(field, mode, value string) string {
	text, _ := json.Marshal(value)
	return fmt.Sprintf(`{"ruleKey":"system:update-field","parameters":{"field":%q,"mode":%q,"value":%s}}`, field, mode, text)
}

// acting is a workflow with actions for new issues and for move 42, and move 7 back.
func acting(name, start, ship string) string {
	return fmt.Sprintf(`{"workflows":[{"name":%q,"statuses":[{"statusReference":"3"},{"statusReference":"1"}],"transitions":[
		{"id":"0","name":"Start","type":"INITIAL","toStatusReference":"1","actions":[%s]},
		{"id":"42","name":"Ship","type":"DIRECTED","links":[{"fromStatusReference":"1"}],"toStatusReference":"3","actions":[%s]},
		{"id":"7","name":"Reopen","type":"DIRECTED","links":[{"fromStatusReference":"3"}],"toStatusReference":"1"}]}]}`, name, start, ship)
}

func useActing(ada *client, name, start, ship string) string {
	ada.site.t.Helper()
	id := ada.want(200, "POST", flows+"/create", acting(name, start, ship)).at("workflows", 0, "id").(string)
	ada.want(204, "PUT", projectFlow, `{"workflowId":"`+id+`"}`)
	return id
}

// brief writes a field's value as an action would.
func brief(v any) string {
	switch x := v.(type) {
	case nil:
		return "none"
	case []any:
		var all []string
		for _, one := range x {
			all = append(all, brief(one))
		}
		return strings.Join(all, ",")
	case map[string]any:
		for _, key := range []string{"accountId", "id"} {
			if id, ok := x[key].(string); ok {
				return id
			}
		}
		data, _ := json.Marshal(x["content"])
		return string(data)
	}
	return fmt.Sprint(v)
}

func addChoices(ada *client, field string) (string, string) {
	ada.site.t.Helper()
	context := ada.want(200, "GET", fieldPath+"/"+field+"/context", "").at("values", 0, "id").(string)
	got := ada.want(200, "POST", fieldPath+"/"+field+"/context/"+context+"/option", `{"options":[{"value":"Red"},{"value":"Blue"}]}`)
	return got.at("options", 0, "id").(string), got.at("options", 1, "id").(string)
}

func TestMoveActions(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	const issue = issuePath + "/DEMO-1"
	field := map[string]string{}
	for _, kind := range []string{"textfield", "textarea", "float", "datepicker", "datetime", "select", "multiselect", "userpicker", "multiuserpicker"} {
		field[kind] = addField(ada, kind)
	}
	red, _ := addChoices(ada, field["select"])
	one, two := addChoices(ada, field["multiselect"])
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	paragraph := func(text string) string {
		return `{"content":[{"text":"` + text + `","type":"text"}],"type":"paragraph"}`
	}
	for n, c := range []struct{ field, mode, value, want string }{
		{"labels", "append", "ui", "ui"},
		{"labels", "append", "shop,big ui", "ui,shop,big"},
		{"labels", "replace", "done", "done"},
		{"labels", "replace", "", ""},
		{"priority", "replace", "1", "1"},
		{"duedate", "replace", "2027-01-31", "2027-01-31"},
		{"duedate", "replace", " ", "none"},
		{"summary", "append", "(done)", "One (done)"},
		{"summary", "replace", "Two", "Two"},
		{"description", "append", "Hello", "[" + paragraph("Hello") + "]"},
		{"description", "append", "A\n\nB", "[" + paragraph("Hello") + "," + paragraph("A") + "," + paragraph("B") + "]"},
		{"description", "replace", "", "none"},
		{field["textfield"], "append", "a", "a"},
		{field["textfield"], "append", "b", "a b"},
		{field["textfield"], "replace", "", "none"},
		{field["textarea"], "replace", "A", "[" + paragraph("A") + "]"},
		{field["textarea"], "append", "B", "[" + paragraph("A") + "," + paragraph("B") + "]"},
		{field["float"], "replace", "2.50", "2.5"},
		{field["datepicker"], "replace", "2027-01-31", "2027-01-31"},
		{field["datetime"], "replace", "2027-01-31T09:00:00.000+0100", "2027-01-31T08:00:00.000+0000"},
		{field["select"], "replace", red, red},
		{field["select"], "replace", "", "none"},
		{field["multiselect"], "append", two, two},
		{field["multiselect"], "append", one + ", " + two, two + "," + one},
		{field["multiselect"], "replace", one, one},
		{field["userpicker"], "replace", s.mei, s.mei},
		{field["multiuserpicker"], "append", s.mei, s.mei},
		{field["multiuserpicker"], "append", s.ada, s.mei + "," + s.ada},
		{field["multiuserpicker"], "replace", "", "none"},
	} {
		useActing(ada, fmt.Sprint("Flow ", n), "", updateField(c.field, c.mode, c.value))
		mei.want(204, "POST", issue+"/transitions", moveTo("42"))
		got := mei.want(200, "GET", issue, "")
		equal(t, fmt.Sprint(n, ": ", c.field, " ", c.mode), brief(got.at("fields", c.field)), c.want)
		equal(t, "status", got.at("fields", "status", "id"), "3")
		mei.want(204, "POST", issue+"/transitions", moveTo("7"))
	}

	// In their order, and each sees what the last one left.
	useActing(ada, "Assigned", "", assignTo("to-selected-user", s.ada)+","+updateField("labels", "replace", "a")+","+updateField("labels", "append", "b")+","+assignTo("to-current-user", ""))
	mei.want(204, "POST", issue+"/transitions", moveTo("42"))
	got := mei.want(200, "GET", issue, "")
	equal(t, "mover", got.at("fields", "assignee", "accountId"), s.mei)
	equal(t, "labels", brief(got.at("fields", "labels")), "a,b")
	unread(ada, 0)
	for n, kind := range []string{"to-unassigned", "to-default-user"} {
		mei.want(204, "PUT", issue+"/assignee", person(s.mei))
		mei.want(204, "POST", issue+"/transitions", moveTo("7"))
		useActing(ada, fmt.Sprint("Nobody ", n), "", assignTo(kind, ""))
		mei.want(204, "POST", issue+"/transitions", moveTo("42"))
		equal(t, kind, mei.want(200, "GET", issue, "").at("fields", "assignee"), nil)
	}
}

// The person who moves needs no permission for what the actions do.
func TestActionsAfterTheDialog(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	const issue = issuePath + "/DEMO-1"
	text := addField(ada, "textfield")
	screen := moveScreenID(ada, moveField("labels", true)+","+moveField(text, true)+","+moveField("assignee", false))
	flow := strings.Replace(acting("Flow", "", updateField("labels", "append", "shipped")+","+updateField(text, "replace", "from the action")+","+assignTo("to-selected-user", s.ada)),
		`"id":"42"`, `"transitionScreen":{"ruleKey":"system:transition-screen","parameters":{"screenId":"`+screen+`"}},"id":"42"`, 1)
	id := ada.want(200, "POST", flows+"/create", flow).at("workflows", 0, "id").(string)
	ada.want(204, "PUT", projectFlow, `{"workflowId":"`+id+`"}`)
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	role := fmt.Sprint(ada.want(200, "POST", restPath+"/role", `{"name":"Mover"}`).at("id"))
	allow(ada, role, "BROWSE_PROJECTS", "TRANSITION_ISSUES")
	ada.want(204, "PUT", demoMembers+"/"+s.mei+"?role=Mover", "")

	// The dialog is still judged by itself.
	fields := func(text2, more string) string {
		return moveWith("42", `,"fields":{"labels":["ui"],"`+text+`":`+text2+more+`}`)
	}
	if mei.want(400, "POST", issue+"/transitions", moveTo("42")).at("errors", text) == nil {
		t.Error("no error for the required field")
	}
	if mei.want(400, "POST", issue+"/transitions", fields(`"typed"`, `,"assignee":null`)).at("errors", "assignee") == nil {
		t.Error("no error for the assignee")
	}
	equal(t, "nothing happened", mei.want(200, "GET", issue+"/changelog", "").at("total"), 0.0)
	mei.want(204, "POST", issue+"/transitions", fields(`"typed"`, ""))
	got := mei.want(200, "GET", issue, "")
	equal(t, "labels", brief(got.at("fields", "labels")), "ui,shipped")
	equal(t, "text", got.at("fields", text), "from the action")
	equal(t, "assignee", got.at("fields", "assignee", "accountId"), s.ada)
	log := mei.want(200, "GET", issue+"/changelog", "")
	equal(t, "one entry", log.at("total"), 1.0)
	equal(t, "author", log.at("values", 0, "author", "accountId"), s.mei)
	equal(t, "changes", log.texts(log.at("values", 0, "items"), "field"), "status, resolution, assignee, labels, Extra")
	unread(ada, 1)
	equal(t, "why", ada.want(200, "GET", inbox, "").at("values", 0, "kind"), "assignment")
	mei.want(403, "PUT", issue, `{"fields":{"labels":[]}}`)
}

func moveScreenID(ada *client, fields string) string {
	ada.site.t.Helper()
	version := ada.want(200, "GET", moveScreens, "").at("version")
	ada.want(204, "POST", moveScreens, fmt.Sprintf(`{"version":%v,"action":"create","name":"Ship","fields":[%s]}`, version, fields))
	all := ada.want(200, "GET", moveScreens, "").at("screens").([]any)
	return all[len(all)-1].(map[string]any)["id"].(string)
}

func TestStaleActions(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, noamID := newIssueSite(t)
	const issue = issuePath + "/DEMO-1"
	ada.want(204, "PUT", demoMembers+"/"+noamID, "")
	choice, people, text := addField(ada, "multiselect"), addField(ada, "multiuserpicker"), addField(ada, "textfield")
	red, blue := addChoices(ada, choice)
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	mei.want(204, "PUT", issue, `{"fields":{"assignee":{"accountId":"`+s.mei+`"},"`+text+`":"`+strings.Repeat("x", 250)+`"}}`)
	useActing(ada, "Flow", "", strings.Join([]string{
		assignTo("to-selected-user", noamID), updateField(choice, "replace", red+","+blue), updateField(people, "replace", noamID+","+s.ada),
		updateField(text, "append", "too long"), updateField("labels", "append", "moved"),
	}, ","))
	again := func(what string) reply {
		t.Helper()
		mei.want(204, "POST", issue+"/transitions", moveTo("42"))
		got := mei.want(200, "GET", issue, "")
		equal(t, what+": other actions", brief(got.at("fields", "labels")), "moved")
		mei.want(204, "PUT", issue, `{"fields":{"labels":[]}}`)
		mei.want(204, "POST", issue+"/transitions", moveTo("7"))
		return got
	}

	options := fieldPath + "/" + choice + "/context/" + strings.TrimPrefix(choice, "customfield_") + "/option"
	ada.want(200, "PUT", options, `{"options":[{"id":"`+red+`","disabled":true}]}`)
	ada.want(204, "DELETE", demoMembers+"/"+noamID, "")
	got := again("left the project")
	equal(t, "assignee stays", got.at("fields", "assignee", "accountId"), s.mei)
	equal(t, "what is left of the choices", brief(got.at("fields", choice)), blue)
	equal(t, "what is left of the people", brief(got.at("fields", people)), s.ada)
	equal(t, "text stays", len(got.at("fields", text).(string)), 250)

	mei.want(204, "PUT", issue, `{"fields":{"`+people+`":null}}`)
	ada.want(204, "PUT", peoplePath+"/"+noamID, `{"active":false}`)
	ada.want(200, "PUT", options, `{"options":[{"id":"`+blue+`","disabled":true}]}`)
	mei.want(204, "PUT", issue, `{"fields":{"`+choice+`":null}}`)
	got = again("disabled")
	equal(t, "assignee", got.at("fields", "assignee", "accountId"), s.mei)
	equal(t, "no choices", got.at("fields", choice), nil)

	ada.want(200, "POST", fieldPath+"/"+people+"/trash", "")
	mei.want(204, "PUT", issue, `{"fields":{"`+text+`":"short"}}`)
	equal(t, "text fits", again("in the trash").at("fields", text), "short too long")
	ada.want(200, "POST", fieldPath+"/"+people+"/restore", "")
	equal(t, "restored", brief(again("restored").at("fields", people)), s.ada)

	// Someone who can move but not be assigned.
	useActing(ada, "Mine", "", assignTo("to-current-user", ""))
	role := fmt.Sprint(ada.want(200, "POST", restPath+"/role", `{"name":"Mover"}`).at("id"))
	allow(ada, role, "BROWSE_PROJECTS", "TRANSITION_ISSUES")
	ada.want(204, "PUT", issue+"/assignee", person(s.ada))
	ada.want(204, "PUT", demoMembers+"/"+s.mei+"?role=Mover", "")
	mei.want(204, "POST", issue+"/transitions", moveTo("42"))
	equal(t, "kept", ada.want(200, "GET", issue, "").at("fields", "assignee", "accountId"), s.ada)
}

func TestActionsAndSecurityLevels(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	const issue = issuePath + "/DEMO-1"
	ada.want(204, "PUT", demoMembers+"/"+noamID, "")
	_, level := secureDemo(ada, `{"name":"Mei","members":[{"type":"user","parameter":"`+s.mei+`"}]},{"name":"Own","members":[{"type":"assignee"}]}`)
	levels := ada.want(200, "GET", securityPath, "").at("issueSecuritySchemes", 0, "id")
	own := ada.want(200, "GET", securityPath+"/"+fmt.Sprint(levels), "").at("levels", 1, "id").(string)
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	ada.want(204, "PUT", issue, `{"fields":{"security":{"id":"`+level+`"},"assignee":{"accountId":"`+s.mei+`"}}}`)
	useActing(ada, "Flow", "", assignTo("to-selected-user", noamID)+","+updateField("labels", "append", "moved"))
	mei.want(204, "POST", issue+"/transitions", moveTo("42"))
	got := mei.want(200, "GET", issue, "")
	equal(t, "assignee stays", got.at("fields", "assignee", "accountId"), s.mei)
	equal(t, "labels", brief(got.at("fields", "labels")), "moved")
	noam.want(404, "GET", issue, "")
	unread(noam, 0)

	// The assignee sees this level, so the move takes the issue away from Mei and gives it to Noam.
	mei.want(204, "POST", issue+"/transitions", moveTo("7"))
	ada.want(204, "PUT", issue, `{"fields":{"security":{"id":"`+own+`"}}}`)
	mei.want(204, "POST", issue+"/transitions", moveTo("42"))
	mei.want(404, "GET", issue, "")
	equal(t, "new assignee", noam.want(200, "GET", issue, "").at("fields", "assignee", "accountId"), noamID)
	unread(noam, 1)
}

func TestActionsOnNewIssues(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	ada.want(204, "PUT", demoMembers+"/"+noamID, "")
	choice := addField(ada, "select")
	red, blue := addChoices(ada, choice)
	useActing(ada, "Flow", assignTo("to-selected-user", noamID)+","+updateField("labels", "append", "new")+","+updateField(choice, "replace", red), "")
	mei.want(201, "POST", issuePath, strings.Replace(newIssueBody("One"), `"summary"`, `"labels":["ui"],"`+choice+`":{"id":"`+blue+`"},"summary"`, 1))
	got := mei.want(200, "GET", issuePath+"/DEMO-1", "")
	equal(t, "assignee", got.at("fields", "assignee", "accountId"), noamID)
	equal(t, "labels", brief(got.at("fields", "labels")), "ui,new")
	equal(t, "choice", brief(got.at("fields", choice)), red)
	equal(t, "history", mei.want(200, "GET", issuePath+"/DEMO-1/changelog", "").at("total"), 0.0)
	unread(noam, 1)

	// Only the assignee sees new issues. Mei must not lose her own.
	secureDemo(ada, `{"name":"Own","isDefault":true,"members":[{"type":"assignee"}]}`)
	mei.want(201, "POST", issuePath, strings.Replace(newIssueBody("Two"), `"summary"`, `"assignee":{"accountId":"`+s.mei+`"},"summary"`, 1))
	got = mei.want(200, "GET", issuePath+"/DEMO-2", "")
	equal(t, "own", got.at("fields", "assignee", "accountId"), s.mei)
	equal(t, "own choice", brief(got.at("fields", choice)), red)
	unread(noam, 1)
}

func TestSaveMoveActions(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	number, choice, people := addField(ada, "float"), addField(ada, "select"), addField(ada, "multiuserpicker")
	red, blue := addChoices(ada, choice)
	const create = flows + "/create"
	for n, bad := range []string{
		assignTo("to-selected-user", "nobody"), assignTo("to-lead", ""),
		updateField("status", "replace", "3"), updateField("project", "replace", "1"), updateField("issuetype", "replace", "1"), updateField("security", "replace", "1"),
		updateField("resolution", "replace", "1"), updateField("sprint", "replace", "1"), updateField("reporter", "replace", s.mei), updateField("assignee", "replace", s.mei),
		updateField("comment", "append", "Hello"), updateField("customfield_1", "replace", "1"), updateField("", "replace", "1"),
		updateField("labels", "append", " "), updateField("labels", "add", "a"), updateField("labels", "replace", strings.Repeat("x", 256)),
		updateField("priority", "replace", "9"), updateField("priority", "replace", "High"), updateField("priority", "replace", ""), updateField("priority", "append", "1"),
		updateField("duedate", "replace", "31.01.2027"), updateField("summary", "replace", ""), updateField("summary", "replace", "a\nb"),
		updateField(number, "replace", "many"), updateField(number, "replace", "null"), updateField(number, "append", "1"),
		updateField(choice, "replace", "Red"), updateField(choice, "replace", red+","+blue), updateField(choice, "replace", "999"),
		updateField(people, "replace", s.mei+",nobody"), updateField(people, "replace", s.mei+","+s.mei),
		`{"ruleKey":"system:trigger-webhook","parameters":{"webhookId":"1"}}`,
	} {
		got := ada.want(400, "POST", create, acting("Bad", "", bad))
		if message := fmt.Sprint(got.at("errorMessages", 0)); !strings.HasPrefix(message, `Actions of the move "Ship": `) {
			t.Errorf("%d: %s", n, message)
		}
	}
	ada.want(400, "POST", create, strings.Replace(acting("Bad", "", assignTo("to-unassigned", "")), `"actions"`, `"Actions"`, 2))
	mei.want(403, "POST", create, acting("Bad", "", ""))

	id := ada.want(200, "POST", create, acting("Flow", assignTo("to-current-user", ""), updateField(people, "replace", s.mei+" , "+s.ada))).at("workflows", 0, "id").(string)
	read := func() string {
		t.Helper()
		data, err := json.Marshal(ada.want(200, "POST", flows, `{"workflowIds":["`+id+`"]}`).at("workflows", 0, "transitions", 1, "actions"))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	saved := `[{"id":null,"parameters":{"field":"` + people + `","mode":"replace","value":"` + s.mei + `,` + s.ada + `"},"ruleKey":"system:update-field"}]`
	equal(t, "saved", strings.Replace(read(), `{"parameters"`, `{"id":null,"parameters"`, 1), saved)

	// What has become stale can stay.
	update := func(ship string) string {
		version := ada.want(200, "POST", flows, `{"workflowIds":["`+id+`"]}`).at("workflows", 0, "version", "versionNumber")
		return strings.Replace(acting("Flow", "", ship), `"name":"Flow"`, fmt.Sprintf(`"id":%q,"version":{"versionNumber":%v}`, id, version), 1)
	}
	ada.want(200, "POST", fieldPath+"/"+people+"/trash", "")
	ada.want(204, "PUT", peoplePath+"/"+s.mei, `{"active":false}`)
	ada.want(200, "POST", flows+"/update", update(updateField(people, "replace", s.mei)))
	// Left out means none.
	ada.want(200, "POST", flows+"/update", strings.ReplaceAll(update(""), `,"actions":[]`, ""))
	if got := read(); got != "null" && got != "[]" {
		t.Error("actions stayed:", got)
	}
}

func TestDeleteWhatAnActionNames(t *testing.T) {
	t.Parallel()
	_, ada, _, _, _ := newIssueSite(t)
	choice, other := addField(ada, "multiselect"), addField(ada, "multiselect")
	red, blue := addChoices(ada, choice)
	options := fieldPath + "/" + choice + "/context/" + strings.TrimPrefix(choice, "customfield_") + "/option/"
	flow := useActing(ada, "Shipping", "", updateField(choice, "append", blue))
	ada.want(200, "POST", flows+"/create", acting("Another", updateField(choice, "append", blue), ""))
	ada.want(204, "DELETE", options+red, "")
	equal(t, "choice", ada.want(409, "DELETE", options+blue, "").at("errorMessages", 0), "First remove the choice from the moves of these workflows: Another, Shipping.")
	ada.want(200, "POST", fieldPath+"/"+choice+"/trash", "")
	equal(t, "field", ada.want(409, "DELETE", fieldPath+"/"+choice, "").at("errorMessages", 0), "First remove the field from the moves of these workflows: Another, Shipping.")
	ada.want(200, "POST", fieldPath+"/"+other+"/trash", "")
	ada.want(303, "DELETE", fieldPath+"/"+other, "")
	ada.want(200, "POST", fieldPath+"/"+choice+"/restore", "")
	useActing(ada, "Plain", "", "")
	ada.want(204, "DELETE", "/rest/api/3/workflow/"+flow, "")
	ada.want(409, "DELETE", options+blue, "")
}

// Saving a workflow and deleting the choice that it names can't both work.
func TestDeleteChoiceWhileSavingActions(t *testing.T) {
	t.Parallel()
	_, ada, _, _, _ := newIssueSite(t)
	for n := range 5 {
		choice := addField(ada, "select")
		red, _ := addChoices(ada, choice)
		saved := make(chan int, 1)
		go func() {
			code, err := ada.send("POST", flows+"/create", acting(fmt.Sprint("Flow ", n), "", updateField(choice, "replace", red)))
			if err != nil {
				t.Error(err)
			}
			saved <- code
		}()
		deleted, err := ada.send("DELETE", fieldPath+"/"+choice+"/context/"+strings.TrimPrefix(choice, "customfield_")+"/option/"+red, "")
		if err != nil {
			t.Error(err)
		}
		if code := <-saved; !(code == 200 && deleted == 409 || code == 400 && deleted == 204) {
			t.Fatalf("saving gave %d and deleting %d", code, deleted)
		}
	}
}

// Someone who leaves the project while the move waits isn't assigned.
func TestLeavingDuringAnAction(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, noamID := newIssueSite(t)
	ada.want(204, "PUT", demoMembers+"/"+noamID, "")
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	useActing(ada, "Flow", "", assignTo("to-selected-user", noamID))
	tx, err := s.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	if _, err := tx.Exec(t.Context(), "SELECT FROM projects WHERE key = 'DEMO' FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(t.Context(), "DELETE FROM project_members WHERE account_id = $1", noamID); err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() {
		status, err := mei.send("POST", issuePath+"/DEMO-1/transitions", moveTo("42"))
		if err != nil {
			t.Error(err)
		}
		done <- status
	}()
	for waiting := false; !waiting; {
		if err := s.db.QueryRow(t.Context(), `SELECT EXISTS (SELECT 1 FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock')`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	equal(t, "move", <-done, 204)
	got := ada.want(200, "GET", issuePath+"/DEMO-1", "")
	equal(t, "status", got.at("fields", "status", "id"), "3")
	equal(t, "assignee", got.at("fields", "assignee"), nil)
}
