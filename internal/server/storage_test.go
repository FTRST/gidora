package server

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/occupysaas/gidora/internal/attachments"
	"github.com/occupysaas/gidora/internal/s3"
	"github.com/occupysaas/gidora/internal/s3/s3test"
	"github.com/occupysaas/gidora/internal/store/storetest"
)

// storageLimit is large enough for the downloads that are read while a file
// moves.
const storageLimit = 8 << 20

func storageClient(t *testing.T, url string) *s3.Client {
	t.Helper()
	client, err := s3.New(s3.Config{URL: url, Region: s3test.Region, AccessKey: s3test.AccessKey, SecretKey: s3test.SecretKey})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// newStorageSite is newIssueSite with a bucket that files move to.
func newStorageSite(t *testing.T) (s *site, ada, mei, noam *client, bucket *s3test.Server, files *attachments.Service) {
	t.Helper()
	db := storetest.New(t)
	bucket = s3test.New(t)
	store := storageClient(t, bucket.URL)
	handler, err := New(Config{App: fstest.MapFS{}, DB: db, FileLimit: storageLimit, S3: store, S3KeepDays: 7})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	s = &site{t: t, url: srv.URL, db: db}
	s.ada = s.addUser("ada@example.com", "Ada Bello", true)
	s.mei = s.addUser("mei@example.com", "Mei Tanaka", false)
	s.addUser("noam@example.com", "Noam Levy", false)
	ada, mei, noam = s.signIn("ada@example.com"), s.signIn("mei@example.com"), s.signIn("noam@example.com")
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"DEMO","name":"Demo"}`)
	ada.want(204, "PUT", "/rest/gidora/1/project/DEMO/member/"+s.mei, "")
	files = &attachments.Service{DB: db, Store: store, KeepDays: 7}
	return
}

func mustMove(t *testing.T, files *attachments.Service) {
	t.Helper()
	if err := files.MoveDue(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func mustSweep(t *testing.T, files *attachments.Service) {
	t.Helper()
	if err := files.Sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func (s *site) scalar(sql string, args ...any) (n int) {
	s.t.Helper()
	if err := s.db.QueryRow(s.t.Context(), sql, args...).Scan(&n); err != nil {
		s.t.Fatal(err)
	}
	return n
}

func (s *site) keyOf(id string) (key string) {
	s.t.Helper()
	if err := s.db.QueryRow(s.t.Context(), "SELECT coalesce(storage_key, '') FROM attachments WHERE id = $1::text::bigint", id).Scan(&key); err != nil {
		s.t.Fatal(err)
	}
	return key
}

// manyFiles is a form with one file for each content.
func manyFiles(contents ...string) string {
	var body strings.Builder
	for n, content := range contents {
		body.WriteString(strings.TrimSuffix(form(fmt.Sprintf("f%d.txt", n), "text/plain", content), "--gidora--\r\n"))
	}
	body.WriteString("--gidora--\r\n")
	return body.String()
}

func TestFilesMoveToStorage(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, bucket, files := newStorageSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Files"))
	long := strings.Repeat("0123456789abcdef", 40<<10)
	id := mei.want(200, "POST", filesPath, form("report.txt", "text/plain", long)).at(0, "id").(string)
	equal(t, "pieces before moving", s.scalar("SELECT count(*) FROM attachment_pieces"), 2)
	equal(t, "objects before moving", s.scalar("SELECT count(*) FROM attachment_objects"), 0)
	equal(t, "key before moving", s.keyOf(id), "")

	mustMove(t, files)
	key := s.keyOf(id)
	if key == "" {
		t.Fatal("the file didn't move to storage")
	}
	equal(t, "pieces after moving", s.scalar("SELECT count(*) FROM attachment_pieces"), 0)
	equal(t, "objects after moving", s.scalar("SELECT count(*) FROM attachment_objects"), 1)
	obj, ok := bucket.Object(key)
	if !ok || string(obj.Data) != long || obj.ContentType != "text/plain" {
		t.Fatalf("object = %+v, %v", obj, ok)
	}
	equal(t, "the object's file", s.scalar("SELECT attachment_id FROM attachment_objects WHERE key = $1", key), s.scalar("SELECT id FROM attachments WHERE storage_key = $1", key))
	equal(t, "the object is used", s.scalar("SELECT count(*) FROM attachment_objects WHERE key = $1 AND orphaned_at IS NULL", key), 1)

	before := bucket.Requests.Load()
	_, body := ada.download(id, "")
	equal(t, "content", body, long)
	if bucket.Requests.Load() <= before {
		t.Error("the download didn't read from storage")
	}
	res, body := ada.download(id, fmt.Sprintf("bytes=%d-%d", 512<<10-3, 512<<10+2))
	equal(t, "partial", res.StatusCode, 206)
	equal(t, "across pieces", body, "def012")
}

func TestFileMovesDuringDownload(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, bucket, files := newStorageSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Files"))
	long := strings.Repeat("0123456789abcdef", (4<<20)/16)
	id := mei.want(200, "POST", filesPath, form("big.txt", "text/plain", long)).at(0, "id").(string)

	req, err := http.NewRequestWithContext(t.Context(), "GET", s.url+filePath+"content/"+id, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := ada.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 200 {
		t.Fatalf("download = %d", res.StatusCode)
	}
	head := make([]byte, 10)
	if _, err := io.ReadFull(res.Body, head); err != nil {
		t.Fatal(err)
	}
	mustMove(t, files)
	equal(t, "pieces after moving", s.scalar("SELECT count(*) FROM attachment_pieces"), 0)
	if s.keyOf(id) == "" {
		t.Fatal("the file didn't move while it was downloaded")
	}
	before := bucket.Requests.Load()
	rest, err := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "content", string(head)+string(rest), long)
	if bucket.Requests.Load() <= before {
		t.Error("the rest of the download didn't come from storage")
	}
}

func TestStorageFailureKeepsFileInDatabase(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, bucket, files := newStorageSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Files"))
	id := mei.want(200, "POST", filesPath, form("a.txt", "text/plain", "hello")).at(0, "id").(string)

	// The object arrives but the check that it did fails.
	bucket.Fail("", "500")
	if err := files.MoveDue(t.Context()); err == nil {
		t.Fatal("a failed check gave no error")
	}
	equal(t, "key after a failed move", s.keyOf(id), "")
	if s.scalar("SELECT count(*) FROM attachment_pieces WHERE attachment_id = $1::text::bigint", id) == 0 {
		t.Error("the pieces went before the file moved")
	}
	equal(t, "objects in the bucket", len(bucket.Objects()), 1)
	equal(t, "pending objects", s.scalar("SELECT count(*) FROM attachment_objects WHERE attachment_id = $1 AND orphaned_at IS NULL", id), 1)
	_, body := ada.download(id, "")
	equal(t, "content while in the database", body, "hello")

	mustMove(t, files)
	key := s.keyOf(id)
	equal(t, "pieces after the retry", s.scalar("SELECT count(*) FROM attachment_pieces"), 0)
	equal(t, "objects after the retry", len(bucket.Objects()), 1)
	obj, ok := bucket.Object(key)
	if !ok || string(obj.Data) != "hello" {
		t.Fatalf("object = %+v, %v", obj, ok)
	}

	// A store that fails leaves nothing in the bucket.
	second := mei.want(200, "POST", filesPath, form("b.txt", "text/plain", "world")).at(0, "id").(string)
	bucket.Fail("500")
	if err := files.MoveDue(t.Context()); err == nil {
		t.Fatal("a failed store gave no error")
	}
	equal(t, "key after a failed store", s.keyOf(second), "")
	equal(t, "objects in the bucket", len(bucket.Objects()), 1)
	if s.scalar("SELECT count(*) FROM attachment_pieces WHERE attachment_id = $1::text::bigint", second) == 0 {
		t.Error("the pieces went before the object arrived")
	}
	mustMove(t, files)
	equal(t, "objects after the retry", len(bucket.Objects()), 2)
	_, body = ada.download(second, "")
	equal(t, "content", body, "world")
}

func TestHalfMovedObjectIsDeletedLater(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, bucket, files := newStorageSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Files"))
	id := mei.want(200, "POST", filesPath, form("a.txt", "text/plain", "half")).at(0, "id").(string)
	bucket.Fail("", "500")
	if err := files.MoveDue(t.Context()); err == nil {
		t.Fatal("a failed check gave no error")
	}
	equal(t, "objects in the bucket", len(bucket.Objects()), 1)
	s.exec("UPDATE attachment_objects SET created_at = now() - interval '6 days'")
	mustSweep(t, files)
	equal(t, "objects before the wait ends", len(bucket.Objects()), 1)
	s.exec("UPDATE attachment_objects SET created_at = now() - interval '8 days'")
	mustSweep(t, files)
	equal(t, "objects after the wait", len(bucket.Objects()), 0)
	equal(t, "pending objects", s.scalar("SELECT count(*) FROM attachment_objects"), 0)
	if s.scalar("SELECT count(*) FROM attachment_pieces WHERE attachment_id = $1::text::bigint", id) == 0 {
		t.Error("the file left the database")
	}
	mustMove(t, files)
	_, body := ada.download(id, "")
	equal(t, "content", body, "half")
}

func TestDeletedFilesWaitSevenDays(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"file", "issue", "project"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, ada, mei, _, bucket, files := newStorageSite(t)
			ada.want(201, "POST", issuePath, newIssueBody("Files"))
			id := mei.want(200, "POST", filesPath, form("a.txt", "text/plain", "bye")).at(0, "id").(string)
			mustMove(t, files)
			key := s.keyOf(id)
			before := bucket.Requests.Load()
			switch name {
			case "file":
				mei.want(204, "DELETE", filePath+id, "")
			case "issue":
				ada.want(204, "DELETE", issuePath+"/DEMO-1", "")
			case "project":
				ada.want(204, "DELETE", projectPath+"/DEMO?enableUndo=false", "")
			}
			equal(t, "storage requests for a delete", bucket.Requests.Load(), before)
			if _, ok := bucket.Object(key); !ok {
				t.Error("the object went before the wait")
			}
			equal(t, "orphaned objects", s.scalar("SELECT count(*) FROM attachment_objects WHERE attachment_id IS NULL AND orphaned_at IS NOT NULL"), 1)
			s.exec("UPDATE attachment_objects SET orphaned_at = now() - interval '6 days' WHERE orphaned_at IS NOT NULL")
			mustSweep(t, files)
			if _, ok := bucket.Object(key); !ok {
				t.Error("the object went before seven days")
			}
			s.exec("UPDATE attachment_objects SET orphaned_at = now() - interval '8 days' WHERE orphaned_at IS NOT NULL")
			mustSweep(t, files)
			if _, ok := bucket.Object(key); ok {
				t.Error("the object is still there after seven days")
			}
			equal(t, "objects left", s.scalar("SELECT count(*) FROM attachment_objects"), 0)
		})
	}
}

func TestTwoServersMoveFiles(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, bucket, files := newStorageSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Files"))
	contents := []string{"one", "two", "three", "four", "five"}
	added := mei.want(200, "POST", filesPath, manyFiles(contents...))
	equal(t, "files", len(added.body.([]any)), len(contents))

	second := &attachments.Service{DB: s.db, Store: storageClient(t, bucket.URL), KeepDays: 7}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, service := range []*attachments.Service{files, second} {
		wg.Add(1)
		go func(service *attachments.Service) {
			defer wg.Done()
			if err := service.MoveDue(t.Context()); err != nil {
				errs <- err
			}
		}(service)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	equal(t, "files still in the database", s.scalar("SELECT count(*) FROM attachments WHERE storage_key IS NULL"), 0)
	equal(t, "pieces", s.scalar("SELECT count(*) FROM attachment_pieces"), 0)
	equal(t, "objects", len(bucket.Objects()), len(contents))
	found := map[string]bool{}
	for _, obj := range bucket.Objects() {
		found[string(obj.Data)] = true
	}
	for _, content := range contents {
		if !found[content] {
			t.Errorf("no object holds %q", content)
		}
	}
	equal(t, "objects in use", s.scalar("SELECT count(*) FROM attachment_objects WHERE attachment_id IS NOT NULL AND orphaned_at IS NULL"), len(contents))
}

func TestWithoutStorageSettings(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Files"))
	id := mei.want(200, "POST", filesPath, oneFile("here")).at(0, "id").(string)
	files := &attachments.Service{DB: s.db}
	if err := files.MoveDue(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := files.Sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	files.Run(ctx)
	equal(t, "pieces", s.scalar("SELECT count(*) FROM attachment_pieces WHERE attachment_id = $1::text::bigint", id), 1)
	equal(t, "objects", s.scalar("SELECT count(*) FROM attachment_objects"), 0)
	_, body := ada.download(id, "")
	equal(t, "content", body, "here")
}

func TestRefusesToStartWithoutStorageSettings(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, bucket, files := newStorageSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Files"))
	mei.want(200, "POST", filesPath, oneFile("there"))
	mustMove(t, files)
	if _, err := New(Config{App: fstest.MapFS{}, DB: s.db, FileLimit: fileLimit}); err == nil || !strings.Contains(err.Error(), "GIDORA_S3_URL") {
		t.Errorf("New without settings = %v, want an error about GIDORA_S3_URL", err)
	}
	if _, err := New(Config{App: fstest.MapFS{}, DB: s.db, FileLimit: fileLimit, S3: storageClient(t, bucket.URL)}); err != nil {
		t.Errorf("New with settings = %v", err)
	}
}

func TestFileInStorageOnHiddenIssue(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, bucket, files := newStorageSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Secret"))
	id := mei.want(200, "POST", filesPath, oneFile("secret")).at(0, "id").(string)
	mustMove(t, files)
	_, level := secureDemo(ada, `{"name":"Private"}`)
	ada.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"security":{"id":"`+level+`"}}}`)
	before := bucket.Requests.Load()
	mei.want(404, "GET", filePath+"content/"+id, "")
	mei.want(404, "GET", filePath+id, "")
	mei.want(404, "GET", thumbnailPath+id, "")
	equal(t, "storage requests for a hidden file", bucket.Requests.Load(), before)
	_, body := ada.download(id, "")
	equal(t, "content", body, "secret")
	if bucket.Requests.Load() <= before {
		t.Error("a visible file was not read from storage")
	}
}

func TestStorageRangeChecksPermissionAgain(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, bucket, files := newStorageSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Secret"))
	long := strings.Repeat("0123456789abcdef", (4<<20)/16)
	id := mei.want(200, "POST", filesPath, form("big.txt", "text/plain", long)).at(0, "id").(string)
	mustMove(t, files)
	req, err := http.NewRequestWithContext(t.Context(), "GET", s.url+filePath+"content/"+id, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := mei.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 200 {
		t.Fatalf("download = %d", res.StatusCode)
	}
	head := make([]byte, 10)
	if _, err := io.ReadFull(res.Body, head); err != nil {
		t.Fatal(err)
	}
	_, level := secureDemo(ada, `{"name":"Private"}`)
	ada.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"security":{"id":"`+level+`"}}}`)
	before := bucket.Requests.Load()
	rest, err := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if err == nil && len(rest) == len(long)-len(head) {
		t.Error("a hidden file was read to the end")
	}
	equal(t, "storage requests after hiding", bucket.Requests.Load(), before)
}

func TestPreviewsFromStorage(t *testing.T) {
	t.Parallel()
	s, ada, _, _, bucket, files := newStorageSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Picture"))
	id := ada.addFile("DEMO-1", "a.png", pngFile(t, 2000, 1000))
	mustMove(t, files)
	equal(t, "pieces", s.scalar("SELECT count(*) FROM attachment_pieces"), 0)
	equal(t, "previews", s.scalar("SELECT count(*) FROM attachment_previews"), 0)
	before := bucket.Requests.Load()
	res, config := ada.thumb(id)
	equal(t, "status", res.StatusCode, 200)
	equal(t, "width", config.Width, 256)
	equal(t, "height", config.Height, 128)
	equal(t, "previews", s.scalar("SELECT count(*) FROM attachment_previews"), 1)
	if bucket.Requests.Load() <= before {
		t.Error("the preview was not read from storage")
	}
}

func TestFailedSweepIsRepeated(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, bucket, files := newStorageSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Files"))
	id := mei.want(200, "POST", filesPath, form("a.txt", "text/plain", "bye")).at(0, "id").(string)
	mustMove(t, files)
	mei.want(204, "DELETE", filePath+id, "")
	s.exec("UPDATE attachment_objects SET orphaned_at = now() - interval '8 days'")
	bucket.Fail("500")
	if err := files.Sweep(t.Context()); err == nil {
		t.Fatal("a failed delete gave no error")
	}
	equal(t, "objects to delete", s.scalar("SELECT count(*) FROM attachment_objects"), 1)
	mustSweep(t, files)
	equal(t, "objects left", s.scalar("SELECT count(*) FROM attachment_objects"), 0)
	equal(t, "objects in the bucket", len(bucket.Objects()), 0)
}
