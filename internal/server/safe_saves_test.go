package server

import (
	"fmt"
	"strings"
	"testing"
)

const defaultFlow = "00000000-0000-4000-8000-000000000001"

// together sends two requests at once. One must win and the other be told.
func together(t *testing.T, ada, other *client, path, first, second string) {
	t.Helper()
	codes := make(chan int, 2)
	for c, body := range map[*client]string{ada: first, other: second} {
		go func() {
			code, err := c.send("PUT", path, body)
			if err != nil {
				t.Error(err)
			}
			codes <- code
		}()
	}
	if a, b := <-codes, <-codes; min(a, b) >= 300 || max(a, b) != 409 {
		t.Errorf("two saves at once give %d and %d", a, b)
	}
}

func TestRenameWorkflow(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	id := ada.want(200, "POST", flows+"/create", `{"workflows":[{"name":"Shipping",`+graph+`}]}`).at("workflows", 0, "id").(string)
	path := "/rest/gidora/1/workflow/" + id + "/name"
	const good = `{"name":" Delivery ","version":1}`

	s.anonymous().want(401, "PUT", path, good)
	mei.want(403, "PUT", path, good)
	noam.want(403, "PUT", path, good)
	ada.want(404, "PUT", "/rest/gidora/1/workflow/missing/name", good)
	for _, name := range []string{" ", strings.Repeat("é", 256), "default"} {
		refused := ada.want(400, "PUT", path, fmt.Sprintf(`{"name":%q,"version":1}`, name))
		if refused.at("errors", "name") == nil {
			t.Errorf("no message at the field for %q", name)
		}
	}
	ada.want(400, "PUT", path, `{"name":"a\u0000","version":1}`)
	ada.want(400, "PUT", path, `{"name":"Delivery"}`)
	ada.want(409, "PUT", path, `{"name":"Delivery","version":2}`)

	renamed := ada.want(200, "PUT", path, good)
	equal(t, "trimmed", renamed.at("name"), "Delivery")
	equal(t, "version", renamed.at("version"), float64(2))
	ada.want(409, "PUT", path, good)
	update := `{"workflows":[{"id":"` + id + `","version":{"versionNumber":1},` + graph + `}]}`
	ada.want(409, "POST", flows+"/update", update)
	saved := ada.want(200, "POST", flows+"/update", strings.Replace(update, `"versionNumber":1`, `"versionNumber":2`, 1))
	equal(t, "kept", saved.at("workflows", 0, "name"), "Delivery")
	ada.want(200, "PUT", path, `{"name":"DELIVERY","version":3}`)

	// New projects still find the first workflow after it gets another name.
	ada.want(200, "PUT", "/rest/gidora/1/workflow/"+defaultFlow+"/name", `{"name":"Usual","version":1}`)
	equal(t, "default", mei.want(200, "GET", projectFlow, "").at("workflowName"), "Usual")
	ada.want(201, "POST", restPath+"/project", `{"key":"SHOP","name":"Shop"}`)
	equal(t, "new project", ada.want(200, "GET", strings.Replace(projectFlow, "DEMO", "SHOP", 1), "").at("workflowId"), defaultFlow)
	ada.want(409, "DELETE", restPath+"/workflow/"+defaultFlow, "")

	together(t, ada, s.signIn("ada@example.com"), path, `{"name":"One","version":4}`, `{"name":"Two","version":4}`)
}

func TestSafeAssignment(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	made := ada.want(200, "POST", flows+"/create", `{"workflows":[{"name":"One",`+graph+`},{"name":"Two",`+graph+`}]}`)
	one, two := made.at("workflows", 0, "id").(string), made.at("workflows", 1, "id").(string)
	body := func(to, seen string) string {
		return fmt.Sprintf(`{"workflowId":%q,"seenWorkflowId":%q}`, to, seen)
	}
	noam.want(404, "PUT", projectFlow, body(two, one))
	mei.want(403, "PUT", projectFlow, body(two, one))
	ada.want(400, "PUT", projectFlow, `{"workflowId":"`+one+`","seenWorkflowId":1}`)
	ada.want(204, "PUT", projectFlow, body(one, defaultFlow))
	ada.want(409, "PUT", projectFlow, body(two, defaultFlow))
	equal(t, "kept", mei.want(200, "GET", projectFlow, "").at("workflowId"), one)
	ada.want(204, "PUT", projectFlow, body(two, one))
	ada.want(204, "PUT", projectFlow, `{"workflowId":"`+one+`"}`)
	together(t, ada, s.signIn("ada@example.com"), projectFlow, body(two, one), body(defaultFlow, one))
}

func TestSafeColumns(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	const path = "/rest/gidora/1/project/DEMO/board-columns"
	const each = `[{"name":"To Do","statuses":["1"]},{"name":"In Progress","statuses":["2"]},{"name":"Done","statuses":["3"]}]`
	const all = `[{"name":"All","statuses":["1","2","3"]}]`
	body := func(columns, seen string, automatic bool) string {
		return fmt.Sprintf(`{"columns":%s,"seen":{"automatic":%v,"columns":%s}}`, columns, automatic, seen)
	}
	noam.want(404, "PUT", path, body(all, all, false))
	mei.want(403, "PUT", path, body(all, all, false))
	ada.want(204, "PUT", path, body(each, each, true))
	// The same columns, but now someone has chosen them.
	ada.want(409, "PUT", path, body(all, each, true))
	equal(t, "kept", len(mei.want(200, "GET", path, "").at("columns").([]any)), 3)
	ada.want(204, "PUT", path, body(all, each, false))
	ada.want(409, "PUT", path, body("[]", each, false))
	ada.want(204, "PUT", path, `{"columns":`+each+`}`)
	together(t, ada, s.signIn("ada@example.com"), path, body(all, each, false), body("[]", each, false))

	// A status that got another name changes the columns that follow the workflow.
	ada.want(204, "PUT", path, `{"columns":[]}`)
	ada.want(204, "PUT", restPath+"/statuses", `{"statuses":[{"id":"3","name":"Shipped","statusCategory":"DONE"}]}`)
	ada.want(409, "PUT", path, body(all, each, true))
	ada.want(204, "PUT", path, body(all, strings.Replace(each, "Done", "Shipped", 1), true))
}

func TestSafeStatuses(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	const path = "/rest/gidora/1/statuses"
	edit := func(id, name, category, seen, seenCategory string) string {
		return fmt.Sprintf(`{"id":%q,"name":%q,"statusCategory":%q,"seen":{"name":%q,"description":"","statusCategory":%q}}`, id, name, category, seen, seenCategory)
	}
	send := func(edits ...string) string { return `{"statuses":[` + strings.Join(edits, ",") + `]}` }
	name := func(id string) any {
		return mei.want(200, "GET", restPath+"/statuses?id="+id, "").at(0, "name")
	}
	ship := edit("3", "Shipped", "DONE", "Done", "DONE")
	s.anonymous().want(401, "PUT", path, send(ship))
	mei.want(403, "PUT", path, send(ship))
	ada.want(400, "PUT", path, send())
	ada.want(400, "PUT", path, `{"statuses":[{"id":"3","name":"Shipped","statusCategory":"DONE"}]}`)
	ada.want(400, "PUT", path, send(edit("3", "To Do", "DONE", "Done", "DONE")))
	ada.want(400, "PUT", path, send(ship, ship))
	ada.want(404, "PUT", path, send(edit("99", "Shipped", "DONE", "Done", "DONE")))
	ada.want(204, "PUT", path, send(ship))
	equal(t, "saved", name("3"), "Shipped")

	// One stale status stops the whole request.
	ada.want(409, "PUT", path, send(edit("1", "Open", "TODO", "To Do", "TODO"), ship))
	ada.want(409, "PUT", path, send(edit("3", "Sent", "DONE", "Shipped", "TODO")))
	equal(t, "untouched", name("1"), "To Do")
	equal(t, "kept", name("3"), "Shipped")

	// The documented operation has nothing to compare with.
	ada.want(204, "PUT", restPath+"/statuses", `{"statuses":[{"id":"3","name":"Sent","description":"On its way","statusCategory":"DONE"}]}`)
	ada.want(409, "PUT", path, send(edit("3", "Shipped", "DONE", "Sent", "DONE"))) // without the description
	together(t, ada, s.signIn("ada@example.com"), path,
		send(edit("1", "Open", "TODO", "To Do", "TODO")), send(edit("1", "New", "TODO", "To Do", "TODO")))
}
