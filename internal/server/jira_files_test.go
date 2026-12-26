package server

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/occupysaas/gidora/internal/jira"
	"github.com/occupysaas/gidora/internal/jira/jiratest"
)

func TestJiraFiles(t *testing.T) {
	s, ada, mei, noam, id := newIssueSite(t)
	c, err := jira.New("https://example.org", "ada@example.com", "private")
	if err != nil {
		t.Fatal(err)
	}
	fake := jiraTransport{&jiratest.Site{Extended: true}}
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	http.DefaultTransport = fake
	c.FileTransport = fake
	if err := c.Import(t.Context(), []string{"SHOP"}, "", "", s.db, io.Discard); err != nil {
		t.Fatal(err)
	}
	http.DefaultTransport = old
	first, last := issuePath+"/SHOP-1", issuePath+"/SHOP-3"
	restricted := ada.want(200, "GET", first, "").at("fields", "attachment", 0, "id").(string)
	noam.want(404, "GET", filePath+"content/"+restricted, "")
	mei.want(404, "GET", filePath+"content/"+restricted, "")
	noam.want(404, "GET", first+"/watchers", "")
	equal(t, "restricted watches", ada.want(200, "GET", first+"/watchers", "").at("watchCount"), float64(0))
	got := noam.want(200, "GET", last, "")
	files := got.at("fields", "attachment").([]any)
	equal(t, "files", len(files), 2)
	var long string
	for n := range files {
		file := func(field string) any { return got.at("fields", "attachment", n, field) }
		local := file("id").(string)
		mei.want(404, "GET", filePath+"content/"+local, "")
		res, body := noam.download(local, "")
		equal(t, "status", res.StatusCode, 200)
		if file("filename") == "empty" {
			noam.want(403, "DELETE", filePath+local, "")
			equal(t, "empty", body, "")
			continue
		}
		long = local
		equal(t, "clean", file("filename"), "readme.txt")
		equal(t, "type", file("mimeType"), "text/plain")
		equal(t, "created", file("created"), "2026-12-25T12:00:00.000+0000")
		equal(t, "author", got.at("fields", "attachment", n, "author", "accountId"), id)
		equal(t, "pieces", body == strings.Repeat("a", 512<<10)+"end", true)
	}
	history := noam.want(200, "GET", last+"/changelog", "")
	equal(t, "one change", history.at("total"), float64(1))
	equal(t, "mapped", history.at("values", 0, "items", 2, "to"), long)
	equal(t, "removed", history.at("values", 0, "items", 3, "fromString"), "gone.txt")
	mei.want(404, "GET", last+"/watchers", "")
	watches := noam.want(200, "GET", last+"/watchers", "")
	equal(t, "only explicit watch", watches.at("watchCount"), float64(1))
	equal(t, "member", watches.at("watchers", 0, "accountId"), id)
	equal(t, "no auto watch", ada.want(200, "GET", last+"/watchers", "").at("isWatching"), false)
}
