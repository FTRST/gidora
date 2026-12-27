package server

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

const (
	allFiles  = "/rest/gidora/1/files"
	demoFiles = "/rest/gidora/1/project/DEMO/files"
	noRoom    = "This project has no room for more files. Delete some, or ask a server administrator for more room."
	noFit     = "These files don't fit in the room that this project has left. Send fewer or smaller files, or ask a server administrator for more room."
)

// oneFile is a form with one file of this content.
func oneFile(content string) string { return form("a.txt", "text/plain", content) }

// twoFiles is a form with two files.
func twoFiles(first, second string) string {
	return strings.TrimSuffix(oneFile(first), "--gidora--\r\n") + oneFile(second)
}

// limitOf is the body that sets a limit in bytes.
func limitOf(bytes int) string { return fmt.Sprintf(`{"limit":%d}`, bytes) }

// wantUse checks what c reads about the files of DEMO. limit is nil or a float64.
func wantUse(t *testing.T, c *client, used int, limit any, own bool) {
	t.Helper()
	got := c.want(200, "GET", demoFiles, "")
	equal(t, "used", got.at("used"), float64(used))
	equal(t, "limit", got.at("limit"), limit)
	equal(t, "own", got.at("own"), own)
}

func TestFileLimit(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Full"))
	wantUse(t, ada, 0, nil, false)
	first := mei.want(200, "POST", filesPath, oneFile("1234")).at(0, "id").(string)
	ada.want(204, "PUT", allFiles, limitOf(10))
	wantUse(t, ada, 4, 10.0, false)

	// A request that doesn't fit leaves none of its files, also not the ones
	// that would have fitted alone.
	refused := mei.want(413, "POST", filesPath, oneFile("1234567"))
	equal(t, "one file", refused.at("errorMessages", 0), noFit)
	equal(t, "room for one file", refused.at("errors", "room"), "some")
	equal(t, "two files", mei.want(413, "POST", filesPath, twoFiles("123", "4567")).at("errorMessages", 0), noFit)
	// A file that is too large for any project says nothing about room.
	equal(t, "too large", mei.want(413, "POST", filesPath, oneFile(strings.Repeat("a", fileLimit+1))).at("errors", "room"), nil)
	equal(t, "files", s.count("SELECT count(*) FROM attachments"), 1)
	equal(t, "pieces", s.count("SELECT count(*) FROM attachment_pieces"), 1)

	// Exactly as much as there is room for.
	mei.want(200, "POST", filesPath, twoFiles("123", "456"))
	wantUse(t, ada, 10, 10.0, false)

	// At the limit nothing more comes in, not even an empty file.
	for _, content := range []string{"", "1"} {
		refused = mei.want(413, "POST", filesPath, oneFile(content))
		equal(t, "full", refused.at("errorMessages", 0), noRoom)
		equal(t, "room when full", refused.at("errors", "room"), "none")
	}
	equal(t, "files at the limit", s.count("SELECT count(*) FROM attachments"), 3)

	// Deleting a file makes room again.
	mei.want(204, "DELETE", filePath+first, "")
	wantUse(t, ada, 6, 10.0, false)
	mei.want(200, "POST", filesPath, oneFile("1234"))
}

// Only complete files count: no upload that stopped, and no preview.
func TestWhatCountsAsFileUse(t *testing.T) {
	t.Parallel()
	s, ada, _, _, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Picture"))
	picture := pngFile(t, 2000, 1000)
	id := ada.addFile("DEMO-1", "a.png", picture)
	res, _ := ada.thumb(id)
	equal(t, "preview", res.StatusCode, 200)
	equal(t, "previews", s.count("SELECT count(*) FROM attachment_previews"), 1)
	s.exec(`INSERT INTO attachments (issue_id, author_account_id, filename, mime_type, size)
		SELECT id, $1, 'half', 'text/plain', 1000 FROM issues`, s.ada)
	wantUse(t, ada, len(picture), nil, false)
	ada.want(204, "PUT", demoFiles, limitOf(len(picture)+1))
	ada.want(200, "POST", filesPath, oneFile("1"))
}

// Files on issues that someone can't see fill the project for them too.
func TestFileLimitWithHiddenIssues(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	_, level := secureDemo(ada, `{"name":"Private"}`)
	ada.issues(2)
	ada.want(200, "POST", filesPath, oneFile("1234"))
	ada.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"security":{"id":"`+level+`"}}}`)
	mei.want(404, "GET", issuePath+"/DEMO-1", "")
	ada.want(204, "PUT", demoFiles, limitOf(5))
	const other = issuePath + "/DEMO-2/attachments"
	mei.want(413, "POST", other, oneFile("12"))
	mei.want(200, "POST", other, oneFile("1"))
	mei.want(413, "POST", other, oneFile("1"))
}

func TestFileLimitChanges(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Full"))
	id := mei.want(200, "POST", filesPath, oneFile("12345678")).at(0, "id").(string)
	ada.want(204, "PUT", allFiles, limitOf(10))

	// A lower limit deletes nothing. It stops new files.
	ada.want(204, "PUT", allFiles, limitOf(5))
	wantUse(t, ada, 8, 5.0, false)
	_, content := mei.download(id, "")
	equal(t, "kept", content, "12345678")
	mei.want(413, "POST", filesPath, oneFile("1"))

	// The project's own limit counts, whether the default is lower, higher or gone.
	ada.want(204, "PUT", demoFiles, limitOf(9))
	wantUse(t, ada, 8, 9.0, true)
	mei.want(413, "POST", filesPath, oneFile("12"))
	mei.want(200, "POST", filesPath, oneFile("1"))
	for _, standard := range []string{limitOf(100), `{"limit":null}`} {
		ada.want(204, "PUT", allFiles, standard)
		wantUse(t, ada, 9, 9.0, true)
		mei.want(413, "POST", filesPath, oneFile("1"))
	}
	ada.want(204, "PUT", demoFiles, limitOf(0))
	wantUse(t, ada, 9, 0.0, true)
	mei.want(413, "POST", filesPath, oneFile(""))

	// Without its own limit the default applies again. Here there is none.
	ada.want(204, "PUT", demoFiles, `{"limit":null}`)
	wantUse(t, ada, 9, nil, false)
	mei.want(200, "POST", filesPath, oneFile("123456789012345"))
	ada.want(204, "PUT", allFiles, limitOf(30))
	wantUse(t, ada, 24, 30.0, false)
	mei.want(413, "POST", filesPath, oneFile("1234567"))
}

func TestFileUseOfEveryProject(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	ada.want(201, "POST", projectPath, `{"key":"SHOP","name":"Shop"}`)
	ada.want(201, "POST", issuePath, newIssueBody("Full"))
	mei.want(200, "POST", filesPath, oneFile("1234"))
	ada.want(204, "PUT", demoFiles, limitOf(6))

	list := ada.want(200, "GET", allFiles, "")
	equal(t, "default", list.at("defaultLimit"), nil)
	equal(t, "projects", len(list.at("projects").([]any)), 2)
	for n, want := range []string{"map[deleted:false key:DEMO limit:6 name:Demo used:4]", "map[deleted:false key:SHOP limit:<nil> name:Shop used:0]"} {
		project := list.at("projects", n).(map[string]any)
		delete(project, "id")
		equal(t, "project", fmt.Sprint(project), want)
	}
	ada.want(204, "PUT", allFiles, limitOf(50))
	equal(t, "changed default", ada.want(200, "GET", allFiles, "").at("defaultLimit"), 50.0)

	// A project in the trash still counts, and keeps its limit.
	ada.want(204, "DELETE", projectPath+"/DEMO", "")
	id := s.trashed("DEMO")
	list = ada.want(200, "GET", allFiles, "")
	equal(t, "projects with the trash", len(list.at("projects").([]any)), 2)
	equal(t, "in the trash", fmt.Sprint(list.at("projects", 0)), "map[deleted:true id:"+id+" key:DEMO limit:6 name:Demo used:4]")
	for _, name := range []string{"DEMO", id} {
		ada.want(404, "GET", "/rest/gidora/1/project/"+name+"/files", "")
		ada.want(404, "PUT", "/rest/gidora/1/project/"+name+"/files", limitOf(1))
	}
	ada.want(200, "POST", restorePath(id), `{}`)
	wantUse(t, ada, 4, 6.0, true)
	mei.want(413, "POST", filesPath, oneFile("123"))
	mei.want(200, "POST", filesPath, oneFile("12"))
}

func TestFileLimitAccess(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	s.addUser("lea@example.com", "Lea Moreau", true)
	lea := s.signIn("lea@example.com")
	ada.want(201, "POST", projectPath, `{"key":"SHOP","name":"Shop"}`)
	const shopFiles, missing = "/rest/gidora/1/project/SHOP/files", "/rest/gidora/1/project/NONE/files"
	for _, path := range []string{allFiles, demoFiles} {
		s.anonymous().want(401, "GET", path, "")
		s.anonymous().want(401, "PUT", path, limitOf(1))
	}

	// A member can't read what the project uses, and someone outside learns nothing.
	mei.want(403, "GET", demoFiles, "")
	noam.want(404, "GET", demoFiles, "")
	equal(t, "same answer", fmt.Sprint(noam.want(404, "GET", demoFiles, "").body), fmt.Sprint(noam.want(404, "GET", missing, "").body))

	// Someone who manages the project reads it, and still changes nothing.
	ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+s.mei+"?role=Administrator", "")
	wantUse(t, mei, 0, nil, false)
	mei.want(404, "GET", shopFiles, "")
	for _, c := range []*client{mei, noam} {
		c.want(403, "GET", allFiles, "")
		c.want(403, "PUT", allFiles, limitOf(1))
		for _, path := range []string{demoFiles, shopFiles, missing} {
			c.want(403, "PUT", path, limitOf(1))
		}
	}
	wantUse(t, ada, 0, nil, false)
	equal(t, "default", ada.want(200, "GET", allFiles, "").at("defaultLimit"), nil)

	// A server administrator needs no role in the project.
	lea.want(204, "PUT", demoFiles, limitOf(7))
	wantUse(t, lea, 0, 7.0, true)
	lea.want(204, "PUT", allFiles, limitOf(8))
	equal(t, "projects", len(lea.want(200, "GET", allFiles, "").at("projects").([]any)), 2)
	lea.want(404, "GET", missing, "")
	lea.want(404, "PUT", missing, limitOf(1))
	lea.want(204, "PUT", "/rest/gidora/1/project/demo/files", limitOf(9))
	wantUse(t, mei, 0, 9.0, true)
}

func TestFileLimitBodies(t *testing.T) {
	t.Parallel()
	_, ada, _, _, _ := newIssueSite(t)
	for _, path := range []string{allFiles, demoFiles} {
		for _, bad := range []string{``, `{}`, `[]`, `null`, `5`, `{"limit":-1}`, `{"limit":1.5}`, `{"limit":"5"}`, `{"limit":true}`,
			`{"limit":9223372036854775808}`, `{"limit":5} x`, `{"Limit":5}`} {
			ada.want(400, "PUT", path, bad)
		}
		if ada.want(400, "PUT", path, `{"limit":-1}`).at("errors", "limit") == nil {
			t.Error("no message at the field")
		}
		for _, good := range []string{`{"limit":9223372036854775807}`, `{"limit":0}`, `{"limit":null}`} {
			ada.want(204, "PUT", path, good)
		}
	}
	wantUse(t, ada, 0, nil, false)
}

// begin sends a form with files except for its end. finish sends the end and
// returns the answer.
func (c *client) begin(path, body string) (finish func() (int, error)) {
	t := c.site.t
	t.Helper()
	const end = len("\r\n--gidora--\r\n")
	read, write := io.Pipe()
	req, err := http.NewRequestWithContext(t.Context(), "POST", c.site.url+path, read)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "multipart/form-data; boundary=gidora")
	type answer struct {
		status int
		err    error
	}
	done := make(chan answer, 1)
	go func() {
		res, err := c.http.Do(req)
		if err != nil {
			done <- answer{0, err}
			return
		}
		done <- answer{res.StatusCode, res.Body.Close()}
	}()
	if _, err := io.WriteString(write, body[:len(body)-end]); err != nil {
		t.Fatal(err)
	}
	return func() (int, error) {
		if _, err := io.WriteString(write, body[len(body)-end:]); err != nil {
			return 0, err
		}
		if err := write.Close(); err != nil {
			return 0, err
		}
		a := <-done
		return a.status, a.err
	}
}

// Two uploads that each fit can't both take the last room.
func TestFileLimitForUploadsAtOnce(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Full"))
	ada.want(204, "PUT", allFiles, limitOf(10))
	// Both begin while the project is empty, so both get past the first check.
	uploads := []func() (int, error){ada.begin(filesPath, oneFile("123456")), mei.begin(filesPath, oneFile("123456"))}
	for s.count("SELECT count(*) FROM attachments WHERE created_at IS NULL") < len(uploads) {
	}
	// Both end at the same moment: they wait for the project, which this holds.
	tx, err := s.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	if _, err := tx.Exec(t.Context(), "SELECT FROM projects WHERE key = 'DEMO' FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	codes := make(chan int, len(uploads))
	for _, finish := range uploads {
		go func() {
			code, err := finish()
			if err != nil {
				t.Error(err)
			}
			codes <- code
		}()
	}
	s.waiting(len(uploads))
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if a, b := <-codes, <-codes; min(a, b) != 200 || max(a, b) != 413 {
		t.Errorf("two uploads at once give %d and %d", a, b)
	}
	equal(t, "files", s.count("SELECT count(*) FROM attachments"), 1)
	wantUse(t, ada, 6, 10.0, false)
}
