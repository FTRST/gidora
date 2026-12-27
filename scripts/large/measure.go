package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"text/tabwriter"
	"time"
)

type person struct {
	email, name string
	admin       bool
	http        *http.Client
	keys        []string // of issues in the large project that this person can see
}

// An administrator, a member of the large team, and someone who sees a twentieth
// of the large project.
var people = []*person{
	{email: "ada@example.com", name: "Ada Bello", admin: true},
	{email: "mei@example.com", name: "Mei Tanaka"},
	{email: "noam@example.com", name: "Noam Levy"},
}

// limit is what is good enough. See docs/designs/p13-large-projects.md.
type limit struct{ median, slowest time.Duration }

var (
	read   = limit{300 * time.Millisecond, time.Second}
	heavy  = limit{time.Second, 2 * time.Second} // searches for watchers or text
	change = limit{300 * time.Millisecond, time.Second}
	status = limit{10 * time.Second, 10 * time.Second}
)

// margin is how much longer than its limit an answer may take with -limits.
const margin = 2

type request struct {
	name   string
	limit  limit
	method string // GET without one
	path   string
	body   any
	guest  bool // whether the third person may do it too, always true for GET
	admin  bool // only for the first person
}

type site struct {
	url    string
	table  *tabwriter.Writer
	broken []string
	slow   []string
}

func (s *site) send(ctx context.Context, p *person, method, path string, body, out any) (time.Duration, error) {
	var data []byte
	if body != nil {
		var err error
		if data, err = json.Marshal(body); err != nil {
			return 0, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, s.url+path, bytes.NewReader(data))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	start := time.Now()
	res, err := p.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = res.Body.Close() }()
	answer, err := io.ReadAll(res.Body)
	took := time.Since(start)
	if err != nil {
		return took, err
	}
	if res.StatusCode >= 300 {
		return took, fmt.Errorf("%s %s answered %d: %.200s", method, path, res.StatusCode, answer)
	}
	if out != nil {
		err = json.Unmarshal(answer, out)
	}
	return took, err
}

// report prints one line. failure is the first request that wasn't answered.
func (s *site) report(who, name string, l limit, took []time.Duration, failure error) {
	slices.Sort(took)
	median, slowest := took[len(took)/2], took[len(took)-1]
	note := ""
	switch {
	case failure != nil:
		note = "FAILED"
		s.broken = append(s.broken, fmt.Sprintf("%s, %s: %v", name, who, failure))
	case median > margin*l.median || slowest > margin*l.slowest:
		note = "TOO SLOW"
		s.slow = append(s.slow, fmt.Sprintf("%s, %s: median %d ms, slowest %d ms", name, who, median.Milliseconds(), slowest.Milliseconds()))
	case median > l.median || slowest > l.slowest:
		note = "over the limit"
	}
	_, _ = fmt.Fprintf(s.table, "%s\t%s\t%d\t%d\t%s\n", name, who, median.Milliseconds(), slowest.Milliseconds(), note)
}

func jql(query string) string {
	return "/rest/api/3/search/jql?maxResults=50&fields=summary,status,assignee,priority,updated&jql=" + url.QueryEscape(query)
}

func suggest(field, typed string) string {
	return "/rest/api/3/jql/autocompletedata/suggestions?fieldName=" + field + "&fieldValue=" + typed
}

func measure(ctx context.Context, address string, times int, limits bool) error {
	if address == "" {
		return errors.New("set GIDORA_URL to the address of the server")
	}
	s := &site{url: address, table: tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)}
	_, _ = fmt.Fprintln(s.table, "Request\tPerson\tMedian ms\tSlowest ms\t")
	for _, p := range people {
		jar, err := cookiejar.New(nil)
		if err != nil {
			return err
		}
		p.http = &http.Client{Jar: jar, Timeout: time.Minute}
		if _, err := s.send(ctx, p, "POST", "/rest/gidora/1/session", map[string]string{"email": p.email, "password": password}, nil); err != nil {
			return err
		}
		var found struct{ Issues []struct{ Key string } }
		if _, err := s.send(ctx, p, "GET", "/rest/api/3/search/jql?maxResults=200&fields=key&jql="+url.QueryEscape("project = LARGE AND status = Review ORDER BY key"), nil, &found); err != nil {
			return err
		}
		for _, i := range found.Issues {
			p.keys = append(p.keys, i.Key)
		}
		if len(p.keys) < 2*times+1 { // some go to someone else
			return fmt.Errorf("%s sees too few issues", p.name)
		}
	}
	// Nobody changes an issue that someone else changed before. Hidden issues make
	// the lists of people differ, so the places in them say nothing.
	mine := people[0].keys[:times]
	people[1].keys = slices.DeleteFunc(people[1].keys, func(key string) bool { return slices.Contains(mine, key) })
	boards := map[string]int{}
	var guest string
	for _, key := range []string{"LARGE", "PLAN"} {
		var found struct{ Values []struct{ ID int } }
		if _, err := s.send(ctx, people[0], "GET", "/rest/agile/1.0/board?projectKeyOrId="+key, nil, &found); err != nil {
			return err
		}
		boards[key] = found.Values[0].ID
	}
	var me struct{ AccountID string }
	if _, err := s.send(ctx, people[1], "GET", "/rest/api/3/myself", nil, &me); err != nil {
		return err
	}
	guest = me.AccountID
	board := func(key, list string) string {
		return fmt.Sprintf("/rest/software/1.0/board/%d/%s?maxResults=100&fields=summary,status,issuetype,priority,assignee,security", boards[key], list)
	}
	const issue = "/rest/api/3/issue/{key}"

	for _, r := range []request{
		{name: "Issue", path: issue},
		{name: "Issue: comments", path: issue + "/comment?maxResults=50"},
		{name: "Issue: history", path: issue + "/changelog"},
		{name: "Issue: moves", path: issue + "/transitions"},
		{name: "Issue: fields to edit", path: issue + "/editmeta"},
		{name: "Issue: watchers", path: issue + "/watchers"},
		{name: "Issue: permissions", path: "/rest/api/3/mypermissions?issueKey={key}"},
		{name: "Projects", path: "/rest/api/3/project/search?maxResults=50"},
		{name: "People to assign", path: "/rest/api/3/user/assignable/search?project=LARGE&query=person"},
		{name: "Notifications", path: "/rest/gidora/1/notifications"},
		{name: "Unread notifications", path: "/rest/gidora/1/notifications/count"},
		{name: "Labels", path: "/rest/api/3/label"},
		{name: "Boards", path: "/rest/agile/1.0/board?maxResults=100"},
		{name: "Board: columns and counts", path: "/rest/gidora/1/project/LARGE/board-columns"},
		{name: "Board: 100 cards", path: board("LARGE", "issue")},
		{name: "Board: 100 cards of a column", path: "/rest/gidora/1/project/LARGE/board-issues?status=3&maxResults=100&fields=summary,status,issuetype,priority,assignee,security"},
		{name: "Board: a page far down", path: board("LARGE", "issue") + "&nextPageToken=60000000000000.1"},
		{name: "Backlog: 100 issues", path: board("LARGE", "backlog")},
		{name: "Backlog: estimates", path: "/rest/gidora/1/project/LARGE/backlog-estimates"},
		{name: "Sprint board: columns", path: "/rest/gidora/1/project/PLAN/board-columns"},
		{name: "Sprint board: 100 cards", path: board("PLAN", "issue")},
		{name: "Sprint backlog: 100 issues", path: board("PLAN", "backlog")},
		{name: "Sprint backlog: estimates", path: "/rest/gidora/1/project/PLAN/backlog-estimates"},
		{name: "Closed sprints", path: "/rest/gidora/1/project/PLAN/closed-sprints"},
		{name: "Search: everything", path: jql("")},
		{name: "Search: project", path: jql("project = LARGE")},
		{name: "Search: project by key", path: jql("project = LARGE ORDER BY key ASC")},
		{name: "Search: recently updated", path: jql("project = LARGE ORDER BY updated DESC")},
		{name: "Search: updated anywhere", path: jql("ORDER BY updated DESC")},
		{name: "Search: my open issues", path: jql("assignee = currentUser() AND statusCategory != Done ORDER BY priority DESC, updated DESC")},
		{name: "Search: reported by me", path: jql("reporter = currentUser()")},
		{name: "Search: one person", path: jql(`project = LARGE AND assignee = "Person 7"`)},
		{name: "Search: status and priority", path: jql("project = LARGE AND status = Testing AND priority = High ORDER BY duedate")},
		{name: "Search: category", path: jql("project = LARGE AND statusCategory = Done")},
		{name: "Search: resolution", path: jql("project = LARGE AND resolution = EMPTY ORDER BY priority")},
		{name: "Search: label", path: jql("project = LARGE AND labels = label-300")},
		{name: "Search: sprint", path: jql("sprint IN openSprints()")},
		{name: "Search: closed sprint", path: jql(`sprint = "Sprint 30"`)},
		{name: "Search: files", path: jql("project = LARGE AND attachments IS NOT EMPTY")},
		{name: "Search: late", path: jql("project = LARGE AND duedate < 1d AND statusCategory != Done ORDER BY duedate")},
		{name: "Search: choice field", path: jql(`project = LARGE AND "Select 1" = "Choice 7"`)},
		{name: "Search: number field", path: jql(`project = LARGE AND "Float 1" > 90 ORDER BY "Float 1" DESC`)},
		{name: "Search: date field", path: jql(`project = LARGE AND "Datepicker 1" > -30d ORDER BY "Datepicker 1"`)},
		{name: "Search: rare field", path: jql(`project = LARGE AND "Textfield 3" IS NOT EMPTY`)},
		{name: "Search: person field", path: jql(`project = LARGE AND "Userpicker 1" = "Person 230"`)},
		{name: "Search: 100 issues, all fields", path: "/rest/api/3/search/jql?maxResults=100&fields=*all&jql=" + url.QueryEscape("project = LARGE")},
		{name: "Search: watched by me", limit: heavy, path: jql("watcher = currentUser()")},
		{name: "Search: watched by someone", limit: heavy, path: jql(`project = LARGE AND watcher = "Person 7" ORDER BY updated DESC`)},
		{name: "Search: nobody watches", limit: heavy, path: jql("project = LARGE AND watcher IS EMPTY")},
		{name: "Search: not watched by me", limit: heavy, path: jql("project = LARGE AND watcher != currentUser() ORDER BY updated DESC")},
		{name: "Search: watched by a group", limit: heavy, admin: true, path: jql(`watcher IN membersOf("Engineering")`)},
		{name: "Search: frequent word", limit: heavy, path: jql("text ~ invoice")},
		{name: "Search: common word by change", limit: heavy, path: jql("text ~ customer ORDER BY updated DESC")},
		{name: "Search: rare word", limit: heavy, path: jql("text ~ zeppelin ORDER BY updated DESC")},
		{name: "Search: unknown word", limit: heavy, path: jql("text ~ nowhere")},
		{name: "Search: two words", limit: heavy, path: jql(`project = LARGE AND text ~ "invoice zeppelin"`)},
		{name: "Search: word in summary", limit: heavy, path: jql("project = LARGE AND summary ~ zeppelin")},
		{name: "Search: word in description", limit: heavy, path: jql("description ~ zeppelin")},
		{name: "Search: frequent in text field", limit: heavy, path: jql(`"Textarea 1" ~ invoice`)},
		{name: "Search: frequent in short field", limit: heavy, path: jql(`"Textfield 1" ~ invoice`)},
		{name: "Search: word in text field", limit: heavy, path: jql(`project = LARGE AND "Textarea 1" ~ zeppelin`)},
		{name: "Suggest: issues", path: suggest("key", "zepp")},
		{name: "Suggest: people", path: suggest("assignee", "person")},
		{name: "Suggest: labels", path: suggest("labels", "30")},
		{name: "Suggest: levels", path: suggest("level", "t")},
		{name: "Count: project", method: "POST", guest: true, path: "/rest/api/3/search/approximate-count", body: map[string]string{"jql": "project = LARGE"}},
		{name: "Count: word", limit: heavy, method: "POST", guest: true, path: "/rest/api/3/search/approximate-count", body: map[string]string{"jql": "text ~ zeppelin"}},
		{name: "Change a summary", limit: change, method: "PUT", path: issue, body: map[string]any{"fields": map[string]string{"summary": "Changed"}}},
		{name: "Assign", limit: change, method: "PUT", path: issue + "/assignee", body: map[string]string{"accountId": guest}},
		{name: "Move to another status", limit: change, method: "POST", path: issue + "/transitions", body: map[string]any{"transition": map[string]string{"id": "3"}}},
		{name: "Comment", limit: change, method: "POST", path: issue + "/comment", body: map[string]any{"body": map[string]any{"type": "doc", "version": 1, "content": []any{
			map[string]any{"type": "paragraph", "content": []any{map[string]string{"type": "text", "text": "Done"}}}}}}},
		{name: "Change the order", limit: change, method: "PUT", path: "/rest/agile/1.0/issue/rank", body: map[string]any{"issues": []string{"{key}"}, "rankBeforeIssue": "{other}"}},
		{name: "Move to the board", limit: change, method: "POST", path: fmt.Sprintf("/rest/agile/1.0/board/%d/issue", boards["LARGE"]), body: map[string]any{"issues": []string{"{key}"}}},
		{name: "Create an issue", limit: change, method: "POST", path: "/rest/api/3/issue", body: map[string]any{"fields": map[string]any{
			"project": map[string]string{"key": "LARGE"}, "issuetype": map[string]string{"name": "Task"}, "summary": "New"}}},
	} {
		if r.method == "" {
			r.method, r.guest = "GET", true
		}
		if r.limit == (limit{}) {
			r.limit = read
		}
		for n, p := range people {
			if n == 2 && !r.guest || n > 0 && r.admin {
				continue
			}
			var took []time.Duration
			var failure error
			for i := range times {
				fill := strings.NewReplacer("{key}", p.keys[i], "{other}", p.keys[len(p.keys)-1])
				var body any
				if r.body != nil {
					data, err := json.Marshal(r.body)
					if err != nil {
						return err
					}
					body = json.RawMessage(fill.Replace(string(data)))
				}
				one, err := s.send(ctx, p, r.method, fill.Replace(r.path), body, nil)
				took = append(took, one)
				if err != nil {
					failure = err
					break
				}
			}
			s.report(p.name, r.name, r.limit, took, failure)
		}
	}
	if err := s.deleteStatus(ctx); err != nil {
		return err
	}
	if err := s.table.Flush(); err != nil {
		return err
	}
	if len(s.broken) > 0 {
		return errors.New("some answers were wrong:\n" + strings.Join(s.broken, "\n"))
	}
	if limits && len(s.slow) > 0 {
		return errors.New("some answers took much too long:\n" + strings.Join(s.slow, "\n"))
	}
	return nil
}

// deleteStatus takes the status of a fifth of the large projects out of their
// workflow, which moves those issues, and deletes it. Someone else reads
// meanwhile and must not wait for it.
func (s *site) deleteStatus(ctx context.Context) error {
	ada, mei := people[0], people[1]
	type reference struct {
		StatusReference string `json:"statusReference"`
	}
	var flows struct {
		Values []struct {
			ID          string
			Version     struct{ VersionNumber int }
			Statuses    []reference
			Transitions []map[string]any
		}
	}
	if _, err := s.send(ctx, ada, "GET", "/rest/api/3/workflows/search?queryString=Large", nil, &flows); err != nil {
		return err
	}
	var statuses []struct{ ID, Name string }
	if _, err := s.send(ctx, ada, "GET", "/rest/api/3/status", nil, &statuses); err != nil {
		return err
	}
	at := slices.IndexFunc(statuses, func(s struct{ ID, Name string }) bool { return s.Name == "Obsolete" })
	if at < 0 || len(flows.Values) != 1 {
		return errors.New("fill the database again: the status Obsolete is gone")
	}
	old, flow := statuses[at].ID, flows.Values[0]
	flow.Statuses = slices.DeleteFunc(flow.Statuses, func(r reference) bool { return r.StatusReference == old })
	flow.Transitions = slices.DeleteFunc(flow.Transitions, func(m map[string]any) bool { return m["toStatusReference"] == old })
	body := map[string]any{"workflows": []any{map[string]any{
		"id": flow.ID, "version": map[string]int{"versionNumber": flow.Version.VersionNumber}, "statuses": flow.Statuses, "transitions": flow.Transitions,
		"defaultStatusMappings": []any{map[string]string{"oldStatusReference": old, "newStatusReference": "3"}},
	}}}

	var reads []time.Duration
	var readFailure error
	reading, stop := context.WithCancel(ctx)
	var done sync.WaitGroup
	done.Go(func() {
		for i := 0; readFailure == nil; i++ {
			took, err := s.send(ctx, mei, "GET", "/rest/api/3/issue/"+mei.keys[i%len(mei.keys)], nil, nil)
			reads, readFailure = append(reads, took), err
			select {
			case <-reading.Done():
				return
			case <-time.After(50 * time.Millisecond):
			}
		}
	})
	replaced, err := s.send(ctx, ada, "POST", "/rest/api/3/workflows/update", body, nil)
	stop()
	done.Wait()
	s.report(ada.name, "Replace a status of many issues", status, []time.Duration{replaced}, err)
	s.report(mei.name, "Open issues meanwhile", read, reads, readFailure)
	if err != nil {
		return nil // reported
	}
	deleted, err := s.send(ctx, ada, "DELETE", "/rest/api/3/statuses?id="+old, nil, nil)
	s.report(ada.name, "Delete that status", status, []time.Duration{deleted}, err)
	return nil
}
