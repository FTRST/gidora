package server

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

// addStatus returns the new status's ID. Include it in the test workflow.
func (s *site) addStatus(name, category string, position int) (id string) {
	s.t.Helper()
	err := s.db.QueryRow(s.t.Context(), "INSERT INTO statuses (name, category, position) VALUES ($1, $2, $3) RETURNING id::text", name, category, position).Scan(&id)
	if err != nil {
		s.t.Fatal(err)
	}
	s.exec("INSERT INTO workflow_statuses SELECT id,$1::integer,$2 FROM workflows", id, position)
	s.exec(`UPDATE workflows SET transitions=transitions || jsonb_build_object('id',$1::text,'toStatusReference',$1::text,'name',$2::text,'type','GLOBAL')`, id, name)
	if position == 0 {
		s.exec(`UPDATE workflows SET transitions=jsonb_set(transitions,'{0,toStatusReference}',to_jsonb($1::text))`, id)
	}
	return id
}

func (s *site) exec(sql string, args ...any) {
	s.t.Helper()
	if _, err := s.db.Exec(s.t.Context(), sql, args...); err != nil {
		s.t.Fatal(err)
	}
}

func moveTo(status string) string { return `{"transition":{"id":"` + status + `"}}` }

func backlogPath(t *testing.T, c *client) string {
	t.Helper()
	return fmt.Sprintf("/rest/agile/1.0/backlog/%v/issue", c.want(200, "GET", boardPath, "").at("values", 0, "id"))
}

func TestMoreStatuses(t *testing.T) {
	t.Parallel()
	s, _, mei, _, _ := newIssueSite(t)
	s.addStatus("Ready", "new", 0)
	rejected := s.addStatus("Rejected", "done", 9)
	backlog := backlogPath(t, mei)
	const issue = issuePath + "/DEMO-1"
	const moves = issue + "/transitions"

	mei.want(201, "POST", issuePath, newIssueBody("One"))
	equal(t, "initial", mei.want(200, "GET", issue, "").at("fields", "status", "name"), "Ready")
	options := mei.want(200, "GET", moves, "")
	equal(t, "moves", options.texts(options.at("transitions"), "name"), "To Do, In Progress, Done, Rejected")

	mei.want(204, "POST", backlog, `{"issues":["DEMO-1"]}`)
	mei.want(204, "POST", moves, moveTo(rejected))
	got := mei.want(200, "GET", issue, "")
	equal(t, "back on the board", got.at("properties", "inBacklog"), false)
	equal(t, "category", got.at("fields", "status", "statusCategory", "key"), "done")
	equal(t, "resolution", got.at("fields", "resolution", "name"), "Done")
	mei.want(400, "POST", backlog, `{"issues":["DEMO-1"]}`)

	s.exec("UPDATE statuses SET name = 'Declined' WHERE id = $1::integer", rejected)
	equal(t, "renamed", mei.want(200, "GET", issue, "").at("fields", "status", "name"), "Declined")
	log := mei.want(200, "GET", issue+"/changelog", "")
	equal(t, "history", log.at("values", 1, "items", 0, "toString"), "Rejected")

	// A name isn't an ID.
	mei.want(400, "POST", moves, moveTo("Ready"))
}

func TestNoFirstStatus(t *testing.T) {
	t.Parallel()
	s, _, mei, _, _ := newIssueSite(t)
	s.exec("UPDATE statuses SET category = 'indeterminate' WHERE category = 'new'")
	mei.want(201, "POST", issuePath, newIssueBody("One"))
}

func TestBacklogAndStatusTogether(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	backlog := backlogPath(t, mei)
	for n := range 20 {
		issue := fmt.Sprintf("DEMO-%d", n+1)
		mei.want(201, "POST", issuePath, newIssueBody("One"))
		var wg sync.WaitGroup
		start := make(chan struct{})
		wg.Go(func() {
			<-start
			if code, err := mei.send("POST", backlog, `{"issues":["`+issue+`"]}`); err != nil || code != 204 && code != 400 {
				t.Errorf("backlog = %d, %v", code, err)
			}
		})
		wg.Go(func() {
			<-start
			if code, err := ada.send("POST", issuePath+"/"+issue+"/transitions", moveTo("2")); err != nil || code != 204 {
				t.Errorf("move = %d, %v", code, err)
			}
		})
		close(start)
		wg.Wait()
		got := mei.want(200, "GET", issuePath+"/"+issue, "")
		equal(t, issue+" status", got.at("fields", "status", "name"), "In Progress")
		equal(t, issue+" in the backlog", got.at("properties", "inBacklog"), false)
	}
}

func TestSearchStatuses(t *testing.T) {
	t.Parallel()
	s, _, mei, _, _ := newIssueSite(t)
	const checked = `Geprüft "neu"`
	for n, status := range []struct{ id, name string }{
		{"1", "To Do"}, {"2", "In Progress"}, {"3", "Done"}, {s.addStatus("Ready", "new", 4), "Ready"},
		{s.addStatus(checked, "indeterminate", 5), checked}, {s.addStatus("Rejected", "done", 6), "Rejected"}, {s.addStatus("3", "new", 7), "3"},
	} {
		mei.want(201, "POST", issuePath, newIssueBody(status.name))
		if n > 0 {
			mei.want(204, "POST", fmt.Sprintf("%s/DEMO-%d/transitions", issuePath, n+1), moveTo(status.id))
		}
	}
	summaries := func(page reply) string {
		var out []string
		for i := range page.at("issues").([]any) {
			out = append(out, page.at("issues", i, "fields", "summary").(string))
		}
		return strings.Join(out, ", ")
	}
	for query, want := range map[string]string{
		`statusCategory = "To Do"`:   "To Do, Ready, 3",
		`statusCategory = done`:      "Done, Rejected",
		`statusCategory IN (new, 3)`: "To Do, Done, Ready, Rejected, 3",
		`statusCategory != done AND status != Ready AND status != "To Do"`: `In Progress, ` + checked + `, 3`,
		`resolution = Done`:                          "Done, Rejected",
		`resolution IS EMPTY AND statusCategory = 4`: "In Progress, " + checked,
		`status = "GEPRÜFT \"NEU\""`:                 checked,
		`status = 3`:                                 "Done", // an ID wins over a name
		`status = Ready`:                             "Ready",
	} {
		page := mei.want(200, "POST", searchPath, fmt.Sprintf(`{"jql":%q,"fields":["summary"]}`, query+" ORDER BY key"))
		equal(t, query, summaries(page), want)
	}
	mei.want(400, "POST", searchPath, searchBody("status = Missing"))

	var got []string
	next := ""
	for range 7 {
		page := mei.want(200, "GET", searchPath+"?maxResults=1&fields=summary&jql=project+%3D+DEMO+ORDER+BY+statusCategory,+key"+next, "")
		got = append(got, summaries(page))
		if page.at("isLast") == true {
			break
		}
		next = "&nextPageToken=" + page.at("nextPageToken").(string)
	}
	equal(t, "pages by category", strings.Join(got, ", "), "To Do, Ready, 3, In Progress, "+checked+", Done, Rejected")
}

func TestStatusLists(t *testing.T) {
	t.Parallel()
	s, _, mei, _, _ := newIssueSite(t)
	s.addStatus("Ready", "new", 0)
	const want = "Ready, To Do, In Progress, Done"
	all := mei.want(200, "GET", restPath+"/status", "")
	equal(t, "statuses", all.texts(all.body, "name"), want)
	types := mei.want(200, "GET", restPath+"/project/DEMO/statuses", "")
	equal(t, "of a type", types.texts(types.at(0, "statuses"), "name"), want)
	id := mei.want(200, "GET", boardPath, "").at("values", 0, "id")
	board := mei.want(200, "GET", fmt.Sprintf("%s/%v/configuration", boardPath, id), "")
	equal(t, "columns", board.texts(board.at("columnConfig", "columns"), "name"), want)

	s.exec("UPDATE statuses SET category = 'new'")
	categories := mei.want(200, "GET", restPath+"/statuscategory", "")
	equal(t, "categories", categories.texts(categories.body, "name"), "To Do, In Progress, Done")
}

// One change must not hide the issue from another that waits for it.
func TestMoveAndEditTogether(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	mei.want(201, "POST", issuePath, newIssueBody("One"))
	const issue = issuePath + "/DEMO-1"
	for n := range 20 {
		var wg sync.WaitGroup
		start := make(chan struct{})
		wg.Go(func() {
			<-start
			if code, err := mei.send("POST", issue+"/transitions", moveTo(fmt.Sprint(n%2+2))); err != nil || code != 204 {
				t.Errorf("move = %d, %v", code, err)
			}
		})
		for _, c := range []*client{ada, mei} {
			wg.Go(func() {
				<-start
				if code, err := c.send("PUT", issue, fmt.Sprintf(`{"fields":{"summary":"Edit %d"}}`, n)); err != nil || code != 204 {
					t.Errorf("edit = %d, %v", code, err)
				}
			})
		}
		close(start)
		wg.Wait()
	}
}
