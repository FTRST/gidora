package server

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const filesPath = issuePath + "/DEMO-1/attachments"
const filePath = "/rest/api/3/attachment/"

// form is a request body with one file. want knows it by its start.
func form(name, kind, content string) string {
	return fmt.Sprintf("--gidora\r\nContent-Disposition: form-data; name=\"file\"; filename=\"%s\"\r\nContent-Type: %s\r\n\r\n%s\r\n--gidora--\r\n", name, kind, content)
}

func (c *client) download(id, requested string) (*http.Response, string) {
	t := c.site.t
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "GET", c.site.url+filePath+"content/"+id, nil)
	if err != nil {
		t.Fatal(err)
	}
	if requested != "" {
		req.Header.Set("Range", requested)
	}
	res, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res, string(data)
}

func (s *site) count(sql string) (n int) {
	s.t.Helper()
	if err := s.db.QueryRow(s.t.Context(), sql).Scan(&n); err != nil {
		s.t.Fatal(err)
	}
	return n
}

func TestAttachments(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Broken"))
	s.anonymous().want(401, "GET", filePath+"meta", "")
	equal(t, "limit", mei.want(200, "GET", filePath+"meta", "").at("uploadLimit"), float64(fileLimit))
	equal(t, "none", len(mei.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", "attachment").([]any)), 0)

	// More than one piece, of exactly the limit.
	long := strings.Repeat("0123456789abcdef", fileLimit/16)
	added := mei.want(200, "POST", filesPath, form("report.txt", "text/plain", long))
	id := added.at(0, "id").(string)
	equal(t, "name", added.at(0, "filename"), "report.txt")
	equal(t, "size", added.at(0, "size"), float64(len(long)))
	equal(t, "type", added.at(0, "mimeType"), "text/plain")
	equal(t, "author", added.at(0, "author", "accountId"), s.mei)
	equal(t, "one", ada.want(200, "GET", filePath+id, "").at("filename"), "report.txt")
	equal(t, "on the issue", ada.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", "attachment", 0, "id"), id)

	res, body := ada.download(id, "")
	equal(t, "content", body == long, true)
	equal(t, "disposition", res.Header.Get("Content-Disposition"), "attachment; filename=report.txt")
	equal(t, "content type", res.Header.Get("Content-Type"), "application/octet-stream")
	equal(t, "policy", strings.Contains(res.Header.Get("Content-Security-Policy"), "sandbox"), true)
	res, body = ada.download(id, fmt.Sprintf("bytes=%d-%d", 512<<10-3, 512<<10+2))
	equal(t, "partial", res.StatusCode, 206)
	equal(t, "across pieces", body, "def012")
	res, _ = ada.download(id, fmt.Sprintf("bytes=%d-", len(long)))
	equal(t, "outside", res.StatusCode, 416)

	// Someone outside the project learns nothing.
	noam.want(404, "GET", filePath+id, "")
	noam.want(404, "GET", filePath+"content/"+id, "")
	noam.want(404, "DELETE", filePath+id, "")
	noam.want(404, "POST", filesPath, form("a.txt", "text/plain", "a"))
	ada.want(404, "GET", filePath+"content/x", "")

	mei.want(204, "DELETE", filePath+id, "")
	mei.want(404, "GET", filePath+id, "")
	log := ada.want(200, "GET", issuePath+"/DEMO-1/changelog", "")
	equal(t, "added", log.at("values", 0, "items", 0, "toString"), "report.txt")
	equal(t, "deleted", log.at("values", 1, "items", 0, "fromString"), "report.txt")
	equal(t, "field", log.at("values", 1, "items", 0, "fieldId"), "attachment")

	// Deleting an issue deletes its files.
	mei.want(200, "POST", filesPath, form("a.txt", "text/plain", "a"))
	ada.want(204, "DELETE", issuePath+"/DEMO-1", "")
	equal(t, "pieces", s.count("SELECT count(*) FROM attachment_pieces"), 0)
}

func TestRefusedAttachments(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Broken"))
	mei.want(413, "POST", filesPath, form("big.txt", "text/plain", strings.Repeat("a", fileLimit+1)))
	mei.want(415, "POST", filesPath, `{}`)
	mei.want(400, "POST", filesPath, "--gidora--\r\n")
	whole := form("a.txt", "text/plain", "a")
	mei.want(400, "POST", filesPath, strings.Replace(whole, `name="file"`, `name="other"`, 1))
	mei.want(400, "POST", filesPath, whole[:len(whole)-14])
	// One bad file refuses the good one too.
	mei.want(400, "POST", filesPath, strings.TrimSuffix(whole, "--gidora--\r\n")+strings.Replace(whole, `name="file"`, `name="other"`, 1))
	mei.want(413, "POST", filesPath, strings.Repeat(strings.TrimSuffix(whole, "--gidora--\r\n"), 21)+"--gidora--\r\n")
	equal(t, "nothing is left", s.count("SELECT count(*) FROM attachments"), 0)

	// Leftovers of a stopped server are never shown, and go away.
	for _, age := range []string{"1 hour", "2 days"} {
		if _, err := s.db.Exec(t.Context(), `INSERT INTO attachments (issue_id, author_account_id, filename, mime_type, started_at)
			SELECT id, $1, 'half', 'text/plain', now() - $2::text::interval FROM issues`, s.mei, age); err != nil {
			t.Fatal(err)
		}
	}
	equal(t, "unfinished", len(mei.want(200, "GET", issuePath+"/DEMO-1", "").at("fields", "attachment").([]any)), 0)
	mei.want(404, "GET", fmt.Sprint(filePath, s.count("SELECT min(id) FROM attachments")), "")
	mei.want(200, "POST", filesPath, form("empty", "text/plain", ""))
	equal(t, "cleaned", s.count("SELECT count(*) FROM attachments"), 2)
}

func TestAttachmentNamesAndTypes(t *testing.T) {
	t.Parallel()
	_, ada, _, _, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Broken"))
	const png = "\x89PNG\r\n\x1a\n and more"
	for _, c := range []struct{ name, kind, content, wantName, wantType, sent string }{
		{"a.png", "image/png", png, "a.png", "image/png", "image/png"},
		{"a.bin", "application/octet-stream", png, "a.bin", "image/png", "image/png"},
		{"a.png", "image/png", "<html><script>x</script>", "a.png", "application/octet-stream", "application/octet-stream"},
		{"a.svg", "image/svg+xml", "<svg/>", "a.svg", "image/svg+xml", "application/octet-stream"},
		{"a.html", "text/html; charset=utf-8", "<p>", "a.html", "text/html", "application/octet-stream"},
		{`C:\\Users\\me\\log.txt`, "text/plain", "x", "log.txt", "text/plain", "application/octet-stream"},
		{"x\u202egnp.exe", "nonsense", "x", "xgnp.exe", "text/plain", "application/octet-stream"},
		{"קובץ.txt", "text/plain", "x", "קובץ.txt", "text/plain", "application/octet-stream"},
		{strings.Repeat("a", 300) + ".txt", "text/plain", "x", strings.Repeat("a", 251) + ".txt", "text/plain", "application/octet-stream"},
	} {
		added := ada.want(200, "POST", filesPath, form(c.name, c.kind, c.content))
		equal(t, "name", added.at(0, "filename"), c.wantName)
		equal(t, "type of "+c.name, added.at(0, "mimeType"), c.wantType)
		res, body := ada.download(added.at(0, "id").(string), "")
		equal(t, "sent type of "+c.name, res.Header.Get("Content-Type"), c.sent)
		equal(t, "content", body, c.content)
		inline := strings.HasPrefix(res.Header.Get("Content-Disposition"), "inline")
		equal(t, "inline "+c.name, inline, c.sent == "image/png")
	}
}

func TestAttachmentsOff(t *testing.T) {
	t.Parallel()
	s, ada, _, _, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Broken"))
	handler, err := New(Config{DB: s.db})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	s.url = srv.URL
	equal(t, "enabled", ada.want(200, "GET", filePath+"meta", "").at("enabled"), false)
	ada.want(403, "POST", filesPath, form("a.txt", "text/plain", "a"))
}
