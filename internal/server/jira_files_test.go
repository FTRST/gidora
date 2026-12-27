package server

import (
	"io"
	"net/http"
	"path"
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

// An import leaves the files in Jira that the project has no room for, whether
// that is known before a file is fetched or only when it has arrived.
func TestJiraFilesWithoutRoom(t *testing.T) {
	// Not parallel, like the other imports: the Jira client uses the default transport.
	for name, late := range map[string]bool{"known before": false, "known after": true} {
		t.Run(name, func(t *testing.T) {
			s, ada, _, _, _ := newIssueSite(t)
			// SHOP has files of 5 bytes, of 512 KiB and 3 bytes, and of none.
			ada.want(204, "PUT", allFiles, limitOf(100))
			if late {
				ada.want(204, "PUT", allFiles, limitOf(fileLimit))
			}
			c, err := jira.New("https://example.org", "ada@example.com", "private")
			if err != nil {
				t.Fatal(err)
			}
			fake := &jiratest.Site{Extended: true}
			var fetched []string
			c.FileTransport = jiraTransport{http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				id := path.Base(r.URL.Path)
				fetched = append(fetched, id)
				if late && id == "103" {
					// The limit goes down while the large file is on its way.
					s.exec("UPDATE file_settings SET project_limit = 100")
				}
				fake.ServeHTTP(w, r)
			})}
			old := http.DefaultTransport
			defer func() { http.DefaultTransport = old }()
			http.DefaultTransport = jiraTransport{fake}
			var out strings.Builder
			err = c.Import(t.Context(), []string{"SHOP"}, "", "", s.db, &out)
			http.DefaultTransport = old
			if err != nil {
				t.Fatal(err)
			}

			report := strings.Join(strings.Fields(out.String()), " ")
			for _, want := range []string{"SHOP-3: skipped", "(no room in the project).", "Files skipped 1", "Files imported 2"} {
				if !strings.Contains(report, want) {
					t.Errorf("no %q in %s", want, out.String())
				}
			}
			want := "101 104"
			if late {
				want = "101 103 104"
			}
			equal(t, "fetched", strings.Join(fetched, " "), want)
			files := ada.want(200, "GET", issuePath+"/SHOP-3", "").at("fields", "attachment").([]any)
			equal(t, "files of the issue", len(files), 1)
			equal(t, "files", s.count("SELECT count(*) FROM attachments"), 2)
			equal(t, "pieces", s.count("SELECT count(*) FROM attachment_pieces"), 1)
			equal(t, "waiting", s.count("SELECT count(*) FROM jira_ids WHERE kind = 'pending_attachment'"), 0)
			got := ada.want(200, "GET", "/rest/gidora/1/project/SHOP/files", "")
			equal(t, "used", got.at("used"), 5.0)
			equal(t, "limit", got.at("limit"), 100.0)
		})
	}
}
