package server

import (
	"fmt"
	"strings"
	"testing"

	"github.com/occupysaas/gidora/internal/access"
)

const webPath = issuePath + "/DEMO-1/remotelink"
const webBody = `{"globalId":"a=b&c","object":{"title":"Guide","url":"https://example.org/a","icon":{"url16x16":"http://example.org/icon"}}}`
const webGlobal = "?globalId=a%3Db%26c"

func TestWebLinks(t *testing.T) {
	t.Parallel()
	_, _, mei, _ := newLinkSite(t)
	equal(t, "empty", len(mei.want(200, "GET", webPath, "").body.([]any)), 0)
	added := mei.want(201, "POST", webPath, webBody)
	id := added.at("id")
	one := webPath + "/" + fmt.Sprint(id)
	equal(t, "icon", mei.want(200, "GET", one, "").at("object", "icon", "url16x16"), "http://example.org/icon")
	replacement := `{"globalId":"a=b&c","object":{"title":"New","url":"http://example.org/b"}}`
	equal(t, "same ID", mei.want(200, "POST", webPath, replacement).at("id"), id)
	got := mei.want(200, "GET", webPath+webGlobal, "")
	equal(t, "same self", got.at("self"), added.at("self"))
	equal(t, "cleared", got.at("object", "icon"), nil)
	equal(t, "title", got.at("object", "title"), "New")
	mei.want(204, "PUT", one, webBody)
	mei.want(204, "PUT", one, webBody)
	equal(t, "list", len(mei.want(200, "GET", webPath, "").body.([]any)), 1)
	mei.want(204, "DELETE", webPath+webGlobal, "")
	mei.want(404, "GET", one, "")
	mei.want(404, "DELETE", webPath+webGlobal, "")
	log := mei.want(200, "GET", issuePath+"/DEMO-1/changelog", "")
	equal(t, "changes", log.at("total"), float64(4))
	equal(t, "added", log.at("values", 0, "items", 0, "toString"), "Guide (https://example.org/a)")
	equal(t, "changed", log.at("values", 1, "items", 0, "toString"), "New (http://example.org/b)")
	equal(t, "removed", log.at("values", 3, "items", 0, "fromString"), "Guide (https://example.org/a)")
}

func TestWebLinkAccess(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam := newLinkSite(t)
	suffix := "/" + fmt.Sprint(mei.want(201, "POST", webPath, webBody).at("id"))
	other := issuePath + "/HIDE-1/remotelink"
	ada.want(201, "POST", other, webBody)
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		ada.want(404, method, other+suffix, webBody)
		noam.want(404, method, webPath+suffix, webBody)
	}
	noam.want(404, "GET", webPath, "")
	noam.want(404, "POST", webPath, webBody)
	ada.want(204, "PUT", demoMembers+"/"+s.mei+"?role=Viewer", "")
	mei.want(200, "GET", webPath+suffix, "")
	mei.want(403, "PUT", webPath+suffix, webBody)
	mei.want(403, "POST", webPath, webBody)
	mei.want(403, "DELETE", webPath+webGlobal, "")
	ada.want(204, "DELETE", webPath+suffix, "")
}

func TestWebLinkInput(t *testing.T) {
	t.Parallel()
	_, _, mei, _ := newLinkSite(t)
	for _, bad := range []string{"javascript:alert(1)", "//example.org", "https:///path", "https://user@example.org", "https://:x@example.org", "https://:80", "https://example.org:70000", "https://example.org\\@other.org"} {
		got := mei.want(400, "POST", webPath, fmt.Sprintf(`{"object":{"title":"Guide","url":%q}}`, bad))
		if got.at("errors", "object.url") == nil {
			t.Errorf("no field error for %q", bad)
		}
	}
	for _, body := range []string{
		"{}",
		strings.Replace(webBody, "Guide", " ", 1),
		strings.Replace(webBody, "Guide", strings.Repeat("x", 256), 1),
		strings.Replace(webBody, "a=b&c", strings.Repeat("x", 256), 1),
		strings.Replace(webBody, `"icon":`, `"summary":"a\u0000b","icon":`, 1),
		strings.Replace(webBody, "http:", "file:", 1),
		strings.Replace(webBody, "/a", "/"+strings.Repeat("x", 2048), 1),
		strings.Replace(webBody, `"icon":`, `"summary":"`+strings.Repeat("x", 16384)+`","icon":`, 1),
	} {
		mei.want(400, "POST", webPath, body)
	}
	mei.want(400, "DELETE", webPath, "")
	mei.want(400, "GET", webPath+"?globalId=", "")
	mei.want(201, "POST", webPath, webBody)
	anonymous := strings.Replace(webBody, `"globalId":"a=b&c",`, "", 1)
	id := mei.want(201, "POST", webPath, anonymous).at("id")
	mei.want(400, "PUT", webPath+"/"+fmt.Sprint(id), webBody)
	mei.want(204, "DELETE", webPath+"/"+fmt.Sprint(id), "")
}

func TestWebLinkLevel(t *testing.T) {
	t.Parallel()
	s, ada, mei, _ := newLinkSite(t)
	mei.want(201, "POST", webPath, webBody)
	ada.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"reporter":{"accountId":"`+s.ada+`"}}}`)
	_, level := secureDemo(ada, `{"name":"Secret","members":[{"type":"user","parameter":"`+s.ada+`"}]}`)
	ada.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"security":{"id":"`+level+`"}}}`)
	mei.want(404, "GET", webPath, "")
	mei.want(404, "GET", webPath+webGlobal, "")
	mei.want(404, "DELETE", webPath+webGlobal, "")
	mei.want(404, "POST", webPath, webBody)
	ada.want(200, "GET", webPath+webGlobal, "")
}

func TestWebLinkLimit(t *testing.T) {
	t.Parallel()
	s, _, mei, _ := newLinkSite(t)
	id := mei.want(200, "GET", issuePath+"/DEMO-1", "").at("id")
	s.exec(`INSERT INTO web_links (issue_id, data)
		SELECT i.id, '{"object":{"title":"Guide","url":"https://example.org"}}'::jsonb
		FROM issues i, generate_series(1, 199)
		WHERE i.id = $1::text::bigint AND `+access.VisibleIssue("i", "$2"), id, s.mei)
	// Two requests for the same global ID compete for the last place.
	start := make(chan struct{})
	results := make(chan int, 2)
	for range 2 {
		go func() {
			<-start
			status, err := mei.send("POST", webPath, webBody)
			if err != nil {
				t.Error(err)
			}
			results <- status
		}()
	}
	close(start)
	a, b := <-results, <-results
	if min(a, b) != 200 || max(a, b) != 201 {
		t.Fatalf("POST returned %d and %d", a, b)
	}
	mei.want(400, "POST", webPath, strings.Replace(webBody, "a=b&c", "other", 1))
	equal(t, "at capacity", len(mei.want(200, "GET", webPath, "").body.([]any)), 200)
}

func TestWebLinkWebhook(t *testing.T) {
	t.Parallel()
	h := newHookSite(t)
	h.mei.want(201, "POST", issuePath, newIssueBody("One"))
	h.deliver()
	h.hook("/a", "jira:issue_updated", "")
	h.mei.want(201, "POST", webPath, webBody)
	h.mei.want(200, "POST", webPath, webBody)
	got := h.deliver()
	if kinds(got) != "jira:issue_updated" {
		t.Fatalf("events: %s", kinds(got))
	}
	equal(t, "field", got[0].at(t, "changelog", "items", 0, "field"), "RemoteIssueLink")
	equal(t, "link", got[0].at(t, "changelog", "items", 0, "toString"), "Guide (https://example.org/a)")
}
