package server

import (
	"fmt"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/notifications"
)

const inbox = "/rest/gidora/1/notifications"

func unread(c *client, want int) {
	c.site.t.Helper()
	equal(c.site.t, "unread", c.want(200, "GET", inbox+"/count", "").at("count"), float64(want))
}

func TestNotificationRecipients(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	mei.want(204, "PUT", autoPath, "false")
	ada.want(201, "POST", issuePath, `{"fields":{"project":{"key":"DEMO"},"issuetype":{"name":"Task"},"summary":"First","assignee":{"accountId":"`+s.mei+`"}}}`)
	unread(mei, 1)
	unread(ada, 0)
	unread(noam, 0)
	addComment(ada, "DEMO-1", "Quiet")
	ada.want(204, "PUT", watchedIssue+"/assignee", `{"accountId":"`+s.mei+`"}`)
	ada.want(204, "PUT", watchedIssue+"/assignee", `{"accountId":null}`)
	ada.want(204, "PUT", watchedIssue, `{"fields":{"summary":"Now"}}`)
	board := ada.want(200, "GET", boardPath, "").at("values", 0, "id")
	ada.want(204, "POST", fmt.Sprintf("/rest/agile/1.0/backlog/%v/issue", board), `{"issues":["DEMO-1"]}`)
	unread(mei, 1)
	ada.want(204, "PUT", watchedIssue+"/assignee", `{"accountId":"`+s.ada+`"}`)
	unread(ada, 0)
	ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+noamID+"?role=Viewer", "")
	noam.want(204, "POST", watchersPath, `"`+noamID+`"`)
	noam.want(403, "POST", watchedIssue+"/comment", commentBody("No"))
	mei.want(204, "POST", watchersPath, `"`+s.mei+`"`)
	ada.want(204, "PUT", watchedIssue, `{"fields":{"assignee":{"accountId":"`+s.mei+`"}}}`)
	unread(mei, 2)
	unread(noam, 0)
	initial := ada.want(200, "GET", watchedIssue, "").at("fields", "status", "name")
	transition := ada.want(200, "GET", watchedIssue+"/transitions", "")
	ada.want(204, "POST", watchedIssue+"/transitions", fmt.Sprintf(`{"transition":{"id":%q}}`, transition.at("transitions", 0, "id")))
	comment := addComment(ada, "DEMO-1", "Private text")
	ada.want(200, "PUT", watchedIssue+"/comment/"+comment, commentBody("Edited"))
	ada.want(200, "PUT", "/rest/api/3/project/DEMO", `{"key":"SHOP","name":"Shop"}`)
	unread(ada, 0)
	unread(noam, 2)
	got := mei.want(200, "GET", inbox, "")
	equal(t, "kinds", got.texts(got.at("values"), "kind"), "comment, status, assignment, assignment")
	equal(t, "key", got.at("values", 3, "issueKey"), "SHOP-1")
	equal(t, "summary", got.at("values", 3, "summary"), "Now")
	equal(t, "actor", got.at("values", 0, "actor", "accountId"), s.ada)
	equal(t, "private", got.at("values", 0, "actor", "emailAddress"), nil)
	equal(t, "comment", got.at("values", 0, "commentId"), comment)
	equal(t, "body", got.at("values", 0, "body"), nil)
	equal(t, "from", got.at("values", 1, "fromStatus"), initial)
	equal(t, "to", got.at("values", 1, "toStatus"), transition.at("transitions", 0, "name"))
	ada.want(204, "DELETE", watchedIssue+"/comment/"+comment, "")
	unread(mei, 3)
	unread(noam, 1)
	ada.want(204, "DELETE", "/rest/gidora/1/project/DEMO/member/"+noamID, "")
	if _, err := s.db.Exec(t.Context(), "DELETE FROM users WHERE account_id = $1", noamID); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := s.db.QueryRow(t.Context(), `SELECT count(*) FROM notifications n JOIN issues i ON i.id = n.issue_id
		WHERE n.recipient = $1 AND i.project_id IN (SELECT visible_projects($2))`, noamID, s.ada).Scan(&left); err != nil {
		t.Fatal(err)
	}
	equal(t, "deleted account", left, 0)
	ada.want(204, "DELETE", watchedIssue, "")
	unread(mei, 0)
}

func TestNotificationPrivacy(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	s.anonymous().want(401, "GET", inbox, "")
	ada.want(201, "POST", issuePath, newIssueBody("Quiet"))
	ada.want(204, "PUT", watchedIssue+"/assignee", `{"accountId":"`+s.mei+`"}`)
	id := mei.want(200, "GET", inbox, "").at("values", 0, "id").(string)
	member := "/rest/gidora/1/project/DEMO/member/" + s.mei
	ada.want(204, "DELETE", member, "")
	for _, c := range []*client{mei, ada, noam} {
		unread(c, 0)
		equal(t, "hidden", len(c.want(200, "GET", inbox, "").at("values").([]any)), 0)
		c.want(404, "PUT", inbox+"/"+id, `{"read":true}`)
		c.want(404, "POST", inbox+"/read", `{"through":"`+id+`"}`)
	}
	addComment(ada, "DEMO-1", "Hidden")
	ada.want(204, "PUT", member+"?role=Viewer", "")
	unread(mei, 1)
	ada.want(204, "PUT", peoplePath+"/"+s.mei, `{"active":false}`)
	addComment(ada, "DEMO-1", "Inactive")
	ada.want(204, "PUT", peoplePath+"/"+s.mei, `{"active":true}`)
	mei = s.signIn("mei@example.com")
	unread(mei, 1)
	addComment(ada, "DEMO-1", "Visible")
	unread(mei, 2)
	mei.want(204, "PUT", inbox+"/"+id, `{"read":true}`)
	unread(mei, 1)
}

func TestNotificationPages(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	for _, q := range []string{"cursor=oops", "cursor=1.-1", "maxResults=0", "maxResults=x", "unread=no", "unread=true&unread=false", "startAt=1"} {
		ada.want(400, "GET", inbox+"?"+q, "")
	}
	ada.want(400, "POST", inbox+"/read", `{"through":1}`)
	ada.want(400, "PUT", inbox+"/1", `{"read":null}`)
	ada.want(404, "PUT", inbox+"/1", `{"read":false}`)
	ada.want(201, "POST", issuePath, newIssueBody("Watch"))
	first := addComment(mei, "DEMO-1", "First")
	second := addComment(mei, "DEMO-1", "Second")
	if _, err := s.db.Exec(t.Context(), `UPDATE notifications SET created_at = now() - interval '1 minute'
		WHERE issue_id IN (SELECT id FROM issues WHERE project_id IN (SELECT visible_projects($1)))`, s.ada); err != nil {
		t.Fatal(err)
	}
	page := ada.want(200, "GET", inbox+"?maxResults=1", "")
	equal(t, "latest", page.at("values", 0, "commentId"), second)
	id := page.at("values", 0, "id").(string)
	third := addComment(mei, "DEMO-1", "Third")
	next := ada.want(200, "GET", inbox+"?cursor="+page.at("nextCursor").(string), "")
	equal(t, "older", next.texts(next.at("values"), "commentId"), first)
	equal(t, "last", next.at("nextCursor"), nil)
	for range 2 {
		ada.want(204, "POST", inbox+"/read", `{"through":"`+id+`"}`)
	}
	unread(ada, 1)
	got := ada.want(200, "GET", inbox+"?unread=true", "")
	equal(t, "arrived later", got.texts(got.at("values"), "commentId"), third)
	ada.want(204, "PUT", inbox+"/"+id, `{"read":false}`)
	unread(ada, 2)
	ada.want(204, "PUT", inbox+"/"+id, `{"read":true}`)
	equal(t, "saved", ada.want(200, "GET", inbox, "").at("values", 1, "read"), true)
	for range 100 {
		addComment(mei, "DEMO-1", "More")
	}
	unread(ada, 100)
	equal(t, "default page", len(ada.want(200, "GET", inbox, "").at("values").([]any)), 50)
	equal(t, "largest page", len(ada.want(200, "GET", inbox+"?maxResults=101", "").at("values").([]any)), 100)
	if _, err := s.db.Exec(t.Context(), `UPDATE notifications SET created_at = now() - interval '91 days'
		WHERE issue_id IN (SELECT id FROM issues WHERE project_id IN (SELECT visible_projects($1)))`, s.ada); err != nil {
		t.Fatal(err)
	}
	unread(ada, 0)
	ada.want(404, "PUT", inbox+"/"+id, `{"read":false}`)
	addComment(mei, "DEMO-1", "Fresh")
	unread(ada, 1)
	var left int
	if err := s.db.QueryRow(t.Context(), `SELECT count(*) FROM notifications n JOIN issues i ON i.id = n.issue_id
		WHERE i.project_id IN (SELECT visible_projects($1))`, s.ada).Scan(&left); err != nil {
		t.Fatal(err)
	}
	equal(t, "bounded cleanup", left, 4)
}

func TestConcurrentNotifications(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, noamID := newIssueSite(t)
	ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+noamID, "")
	ada.want(201, "POST", issuePath, newIssueBody("Shared"))
	var wg sync.WaitGroup
	start := make(chan struct{})
	for _, c := range []*client{ada, mei} {
		wg.Go(func() {
			<-start
			status, err := c.send("PUT", watchedIssue+"/assignee", `{"accountId":"`+noamID+`"}`)
			if status != 204 || err != nil {
				t.Errorf("assign: %d %v", status, err)
			}
		})
	}
	close(start)
	wg.Wait()
	unread(noam, 1)
	unread(ada, 0)
	unread(mei, 0)
	// Transitions cannot yet edit fields. Exercise a mixed save at the delivery boundary.
	ctx := t.Context()
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var issue, change int64
		err := tx.QueryRow(ctx, `INSERT INTO issue_changes (issue_id, author_account_id, created_at, items)
			SELECT id, $1, clock_timestamp(), '[{"field":"status","fromString":"Open","toString":"Ready"},{"field":"assignee"}]'
			FROM issues WHERE project_id IN (SELECT visible_projects($1)) RETURNING issue_id, id`, s.mei).Scan(&issue, &change)
		if err != nil {
			return err
		}
		return notifications.Send(ctx, tx, s.mei, issue, notifications.Event{Assignee: noamID, Status: true, ChangeID: change})
	})
	if err != nil {
		t.Fatal(err)
	}
	unread(mei, 0)
	unread(ada, 1)
	unread(noam, 2)
	equal(t, "assignment wins", noam.want(200, "GET", inbox, "").at("values", 0, "kind"), "assignment")
	equal(t, "other watcher", ada.want(200, "GET", inbox, "").at("values", 0, "kind"), "status")
}

func TestNotificationRollback(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Watch"))
	// The issue timestamp is written after the comment and its notifications.
	if _, err := s.db.Exec(t.Context(), `ALTER TABLE issues ADD CONSTRAINT unchanged CHECK (updated_at = created_at)`); err != nil {
		t.Fatal(err)
	}
	mei.want(500, "POST", watchedIssue+"/comment", commentBody("Rollback"))
	unread(ada, 0)
	equal(t, "rolled back", ada.want(200, "GET", watchedIssue+"/comment", "").at("total"), float64(0))
}
