// Package attachments stores the files on issues and answers their operations.
package attachments

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/events"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/s3"
)

const (
	// pieceSize is part of the stored format: a file's pieces are found by it.
	pieceSize = 512 << 10
	maxFiles  = 20
)

// Service answers the attachment operations.
type Service struct {
	DB   *pgxpool.Pool
	Auth *auth.Service
	// Limit is the largest file in bytes. With 0 nobody can add files.
	Limit int64
	// Store is the bucket that files move to. Nil keeps every file in the
	// database.
	Store *s3.Client
	// KeepDays is how many days an object stays after its file goes. With 0
	// it is 7.
	KeepDays int
	// making has a place for each preview that is made at the same time.
	making chan struct{}
}

// Routes adds the attachment operations.
func (s *Service) Routes(mux *http.ServeMux) {
	const one = "/rest/api/3/attachment"
	s.making = make(chan struct{}, 2)
	mux.HandleFunc("POST /rest/api/3/issue/{issueIdOrKey}/attachments", s.Auth.Require(s.add))
	mux.HandleFunc("GET "+one+"/{id}/expand/raw", s.Auth.Require(s.expand))
	mux.HandleFunc("GET "+one+"/{id}/expand/human", s.Auth.Require(s.expand))
	mux.HandleFunc("GET "+one+"/meta", s.Auth.Require(s.settings))
	mux.HandleFunc("GET "+one+"/content/{id}", s.Auth.Require(s.content))
	mux.HandleFunc("GET "+one+"/thumbnail/{id}", s.Auth.Require(s.thumbnail))
	mux.HandleFunc("GET "+one+"/{id}", s.Auth.Require(s.get))
	mux.HandleFunc("DELETE "+one+"/{id}", s.Auth.Require(s.remove))
	const all, project = "/rest/gidora/1/files", "/rest/gidora/1/project/{projectIdOrKey}/files"
	mux.HandleFunc("GET "+all, s.Auth.Require(s.fileLimits))
	mux.HandleFunc("PUT "+all, s.Auth.Require(s.setDefaultLimit))
	mux.HandleFunc("GET "+project, s.Auth.Require(s.projectUse))
	mux.HandleFunc("PUT "+project, s.Auth.Require(s.setProjectLimit))
}

var errNotFound = httpapi.Fail(http.StatusNotFound, "The attachment was not found.")

func (s *Service) settings(w http.ResponseWriter, _ *http.Request, _ auth.User) error {
	enabled := s.Limit > 0
	httpapi.JSON(w, http.StatusOK, api.AttachmentSettings{Enabled: &enabled, UploadLimit: &s.Limit})
	return nil
}

func (s *Service) find(r *http.Request, viewer auth.User) (issues.Attachment, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return issues.Attachment{}, errNotFound
	}
	found, err := issues.Attachments(r.Context(), s.DB, viewer, "AND a.id = $2", id)
	if err != nil {
		return issues.Attachment{}, err
	}
	if len(found) == 0 {
		return issues.Attachment{}, errNotFound
	}
	return found[0], nil
}

func (s *Service) write(r *http.Request, viewer auth.User, found ...issues.Attachment) ([]map[string]any, error) {
	return Write(r, s.DB, s.Auth.Origin(r), viewer, found...)
}

// Write returns files in the API's format.
func Write(r *http.Request, db metadata.Querier, origin string, viewer auth.User, found ...issues.Attachment) ([]map[string]any, error) {
	ids := make([]string, len(found))
	for n, a := range found {
		ids[n] = a.Author
	}
	people, err := auth.ReadUsers(r.Context(), db, ids)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, len(found))
	for n, a := range found {
		author := people[a.Author].API(origin, viewer)
		out[n] = a.API(origin, &author)
	}
	return out, nil
}

func (s *Service) get(w http.ResponseWriter, r *http.Request, u auth.User) error {
	a, err := s.find(r, u)
	if err != nil {
		return err
	}
	out, err := s.write(r, u, a)
	if err != nil {
		return err
	}
	out[0]["id"] = a.ID // a number here, as documented
	httpapi.JSON(w, http.StatusOK, out[0])
	return nil
}

// images are the types that browsers may show here. They can't hold scripts.
var images = []string{"image/png", "image/jpeg", "image/gif", "image/webp"}

// content sends the file, or the ranges of it that r asks for.
func (s *Service) content(w http.ResponseWriter, r *http.Request, u auth.User) error {
	a, err := s.find(r, u)
	if err != nil {
		return err
	}
	kind, place := "application/octet-stream", "attachment"
	if slices.Contains(images, a.Type) {
		kind, place = a.Type, "inline"
	}
	careful(w.Header(), kind, strconv.FormatInt(a.ID, 10))
	// Large files may take longer than other answers, but not for ever.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(5*time.Minute + time.Duration(a.Size>>10)*time.Second))
	w.Header().Set("Content-Disposition", mime.FormatMediaType(place, map[string]string{"filename": a.Filename}))
	http.ServeContent(w, r, "", a.Created, &file{ctx: r.Context(), db: s.DB, store: s.Store, viewer: u.AccountID, id: a.ID, size: a.Size, key: a.StorageKey, held: -1})
	return nil
}

// careful sets the headers for something that people uploaded.
func careful(h http.Header, kind, version string) {
	h.Set("Content-Type", kind)
	h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; sandbox")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	// The content never changes, but the right to see it can.
	h.Set("Cache-Control", "private, no-cache")
	h.Set("ETag", `"`+version+`"`)
}

// file reads the pieces of an attachment one at a time, or the ranges of its
// object in storage.
type file struct {
	ctx      context.Context
	db       *pgxpool.Pool
	store    *s3.Client
	viewer   string
	id, size int64
	// key names the object in storage. It is empty while the pieces are here.
	key   string
	at    int64
	piece []byte
	held  int64 // the number of piece, or -1
}

func (f *file) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekCurrent:
		offset += f.at
	case io.SeekEnd:
		offset += f.size
	}
	if offset < 0 {
		return 0, errors.New("seek before the start of the file")
	}
	f.at = offset
	return offset, nil
}

func (f *file) Read(p []byte) (int, error) {
	if f.at >= f.size {
		return 0, io.EOF
	}
	number := f.at / pieceSize
	if number != f.held {
		if f.key != "" {
			if err := f.loadStored(number); err != nil {
				return 0, err
			}
		} else {
			err := f.db.QueryRow(f.ctx, `SELECT p.data FROM attachment_pieces p JOIN attachments a ON a.id = p.attachment_id JOIN issues i ON i.id = a.issue_id
				WHERE p.attachment_id = $1 AND p.number = $2 AND `+access.VisibleIssue("i", "$3"), f.id, number, f.viewer).Scan(&f.piece)
			if errors.Is(err, pgx.ErrNoRows) {
				// The pieces went away because the file moved meanwhile.
				if err := f.loadStored(number); err != nil {
					return 0, err
				}
			} else if err != nil {
				return 0, err
			} else {
				f.held = number
			}
		}
	}
	start := f.at % pieceSize
	if start >= int64(len(f.piece)) {
		return 0, io.ErrUnexpectedEOF
	}
	n := copy(p, f.piece[start:])
	f.at += int64(n)
	return n, nil
}

// findStored checks again that viewer may see the file, and reads where it is
// in storage.
func (f *file) findStored() error {
	if f.store == nil {
		return errors.New("the file is in storage but no bucket is set up")
	}
	var key string
	err := f.db.QueryRow(f.ctx, `SELECT coalesce(a.storage_key, '') FROM attachments a JOIN issues i ON i.id = a.issue_id
		WHERE a.id = $1 AND `+access.VisibleIssue("i", "$2"), f.id, f.viewer).Scan(&key)
	if err != nil {
		return err
	}
	if key == "" {
		return errors.New("the file is no longer in the database or in storage")
	}
	f.key = key
	return nil
}

// loadStored reads one piece of the object in storage. As with a piece from
// the database, it checks the right to see the file in the database first.
func (f *file) loadStored(number int64) error {
	if err := f.findStored(); err != nil {
		return err
	}
	start := number * pieceSize
	end := min(start+pieceSize, f.size) - 1
	body, err := f.store.Read(f.ctx, f.key, fmt.Sprintf("bytes=%d-%d", start, end))
	if err != nil {
		return err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, pieceSize))
	if err != nil {
		return err
	}
	if int64(len(data)) != end-start+1 {
		return io.ErrUnexpectedEOF
	}
	f.piece = data
	f.held = number
	return nil
}

// add stores the files in the form. Nobody sees them before all are complete.
func (s *Service) add(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if s.Limit <= 0 {
		return httpapi.Fail(http.StatusForbidden, "Adding files is turned off on this server.")
	}
	// Refuse people without the permission before their files arrive.
	var issue issues.Ref
	err := pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) (err error) {
		issue, err = issues.FindToChange(r, tx, u, access.CreateAttachments)
		return err
	})
	if err != nil {
		return err
	}
	// And everyone, if the project is full. receive checks whether the files fit.
	room, err := Room(r.Context(), s.DB, u.AccountID, issue.ProjectID)
	if err != nil {
		return err
	}
	if room != nil && *room == 0 {
		return errFull
	}
	if _, err := s.DB.Exec(r.Context(), "DELETE FROM attachments WHERE created_at IS NULL AND started_at < now() - interval '1 day'"); err != nil {
		return err
	}
	var ids []int64
	found, err := s.receive(r, u, issue.ID, &ids)
	if err != nil {
		// Also when the sender has gone.
		if _, failed := s.DB.Exec(context.WithoutCancel(r.Context()), "DELETE FROM attachments WHERE id = ANY($1) AND created_at IS NULL", ids); failed != nil {
			return errors.Join(err, failed)
		}
		return err
	}
	out, err := s.write(r, u, found...)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

// receive adds the ID of each file to ids as soon as something of it is stored.
func (s *Service) receive(r *http.Request, u auth.User, issueID int64, ids *[]int64) ([]issues.Attachment, error) {
	form, err := r.MultipartReader()
	if err != nil {
		return nil, httpapi.Fail(http.StatusUnsupportedMediaType, "Send the files as multipart/form-data.")
	}
	broken := httpapi.Fail(http.StatusBadRequest, "The form with the files is not complete.")
	var total int64
	for {
		part, err := form.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, broken
		}
		if part.FormName() != "file" || part.FileName() == "" {
			return nil, httpapi.Fail(http.StatusBadRequest, "Send each file in a form field named file, with its name.")
		}
		if len(*ids) == maxFiles {
			return nil, httpapi.Fail(http.StatusRequestEntityTooLarge, fmt.Sprintf("Send at most %d files at once.", maxFiles))
		}
		id, err := Stage(r.Context(), s.DB, u.AccountID, issueID, u.AccountID, part.FileName())
		if err != nil {
			return nil, err
		}
		*ids = append(*ids, id)
		size, err := StorePieces(r.Context(), s.DB, u.AccountID, issueID, id, part.Header.Get("Content-Type"), part, s.Limit)
		if err == nil && size > s.Limit {
			return nil, httpapi.Fail(http.StatusRequestEntityTooLarge, fmt.Sprintf("%q is larger than %d MiB.", cleanName(part.FileName()), s.Limit>>20))
		}
		if err != nil {
			if errors.Is(err, ErrBroken) {
				return nil, broken
			}
			return nil, err
		}
		total += size
	}
	if len(*ids) == 0 {
		return nil, httpapi.Fail(http.StatusBadRequest, "Send at least one file in a form field named file.")
	}

	var found []issues.Attachment
	err = pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		// The person may have lost the permission since the upload began.
		issue, err := issues.FindToChange(r, tx, u, access.CreateAttachments)
		if err != nil {
			return err
		}
		// Two uploads at once must not both take the last room. FindToChange has
		// locked the row of the project, so the uploads to one project get here
		// one at a time, and each adds up what the ones before it have shown.
		// It took that lock before there were limits, and the check takes none
		// of its own. So no lock is new and none comes in a new order, and
		// nothing can deadlock that couldn't before.
		room, err := Room(r.Context(), tx, u.AccountID, issue.ProjectID)
		if err != nil {
			return err
		}
		if room != nil && total > *room {
			return errNoFit
		}
		if _, err := tx.Exec(r.Context(), `UPDATE attachments a SET created_at = clock_timestamp() FROM issues i
			WHERE a.id = ANY($1) AND a.issue_id = $2 AND i.id = a.issue_id AND `+access.VisibleIssue("i", "$3"), *ids, issue.ID, u.AccountID); err != nil {
			return err
		}
		if found, err = issues.Attachments(r.Context(), tx, u, "AND a.id = ANY($2) AND a.issue_id = $3 ORDER BY a.id", *ids, issue.ID); err != nil {
			return err
		}
		if len(found) != len(*ids) {
			return httpapi.Fail(http.StatusNotFound, "The issue was not found.")
		}
		changes := make([]issues.Change, len(found))
		for n, a := range found {
			changes[n] = issues.Change{Field: "attachment", To: strconv.FormatInt(a.ID, 10), ToText: a.Filename}
		}
		if err := record(r.Context(), tx, u, issue, changes); err != nil {
			return err
		}
		for _, a := range found {
			if err := events.Queue(r.Context(), tx, events.Event{Kind: events.AttachmentCreated, Actor: u.AccountID, Issue: issue.ID, Attachment: a.ID}); err != nil {
				return err
			}
		}
		return nil
	})
	return found, err
}

var ErrBroken = errors.New("the upload stopped")

// Stage creates a hidden file. The caller publishes it by setting created_at.
func Stage(ctx context.Context, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, viewer string, issueID int64, author, name string) (int64, error) {
	var id int64
	err := db.QueryRow(ctx, `INSERT INTO attachments (issue_id, author_account_id, filename, mime_type)
        SELECT i.id, $2, $3, '' FROM issues i WHERE i.id = $1 AND `+access.VisibleIssue("i", "$4")+` RETURNING id`,
		issueID, author, cleanName(name), viewer).Scan(&id)
	if gone(err) {
		return 0, httpapi.Fail(http.StatusNotFound, "The issue was not found.")
	}
	return id, err
}

// StorePieces writes a staged file. A size above limit means the caller must discard it.
func StorePieces(ctx context.Context, db interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}, viewer string, issueID, id int64, declared string, src io.Reader, limit int64) (int64, error) {
	var piece bytes.Buffer
	var size int64
	var kind string
	for number := 0; ; number++ {
		piece.Reset()
		n, err := piece.ReadFrom(io.LimitReader(src, min(pieceSize, limit-size+1)))
		if err != nil {
			return size + n, errors.Join(ErrBroken, err)
		}
		if size += n; size > limit {
			return size, nil
		}
		if number == 0 {
			kind = typeOf(piece.Bytes(), declared)
		}
		if n > 0 {
			tag, err := db.Exec(ctx, `INSERT INTO attachment_pieces (attachment_id, number, data)
                SELECT a.id, $2, $3 FROM attachments a JOIN issues i ON i.id = a.issue_id
                WHERE a.id = $1 AND i.id = $4 AND a.created_at IS NULL AND `+access.VisibleIssue("i", "$5"), id, number, piece.Bytes(), issueID, viewer)
			if gone(err) || err == nil && tag.RowsAffected() == 0 {
				return size, httpapi.Fail(http.StatusNotFound, "The issue was not found.")
			}
			if err != nil {
				return size, err
			}
		}
		if n < pieceSize {
			tag, err := db.Exec(ctx, `UPDATE attachments a SET size = $2, mime_type = $4 FROM issues i
                WHERE a.id = $1 AND i.id = a.issue_id AND a.created_at IS NULL AND `+access.VisibleIssue("i", "$3"), id, size, viewer, kind)
			if err == nil && tag.RowsAffected() == 0 {
				return size, httpapi.Fail(http.StatusNotFound, "The issue was not found.")
			}
			return size, err
		}
	}
}

// gone reports whether err means that the issue was deleted during the upload.
func gone(err error) bool {
	var pg *pgconn.PgError
	return errors.Is(err, pgx.ErrNoRows) || errors.As(err, &pg) && pg.Code == "23503"
}

func record(ctx context.Context, tx pgx.Tx, u auth.User, issue issues.Ref, changes []issues.Change) error {
	if _, err := issues.Record(ctx, tx, issue.ID, u, changes...); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE issues SET updated_at = clock_timestamp()
		WHERE id = $1 AND `+access.VisibleIssue("issues", "$2"), issue.ID, u.AccountID)
	return err
}

func (s *Service) remove(w http.ResponseWriter, r *http.Request, u auth.User) error {
	a, err := s.find(r, u)
	if err != nil {
		return err
	}
	r.SetPathValue("issueIdOrKey", strconv.FormatInt(a.IssueID, 10))
	err = pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		issue, err := issues.FindToChange(r, tx, u, access.BrowseProjects)
		if err != nil {
			return err
		}
		if !issue.Grants.Can(access.DeleteAllAttachments) && (u.AccountID != a.Author || !issue.Grants.Can(access.DeleteOwnAttachments)) {
			return access.Forbidden
		}
		done, err := tx.Exec(r.Context(), `DELETE FROM attachments WHERE id = $1 AND issue_id = $2
			AND EXISTS (SELECT 1 FROM issues i WHERE i.id=$2 AND i.project_id=$3 AND `+access.VisibleIssue("i", "$4")+`)`, a.ID, issue.ID, issue.ProjectID, u.AccountID)
		if err != nil {
			return err
		}
		if done.RowsAffected() == 0 {
			return errNotFound
		}
		if err := record(r.Context(), tx, u, issue, []issues.Change{{Field: "attachment", From: strconv.FormatInt(a.ID, 10), FromText: a.Filename}}); err != nil {
			return err
		}
		outside := u
		outside.Outside = true
		body, err := Write(r, tx, s.Auth.Origin(r), outside, a)
		if err != nil {
			return err
		}
		return events.Queue(r.Context(), tx, events.Event{Kind: events.AttachmentDeleted, Actor: u.AccountID, Issue: issue.ID, Attachment: a.ID, Body: body[0]})
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// typeOf believes the content about being an image that browsers may show, and
// otherwise the sender.
func typeOf(start []byte, declared string) string {
	found, _, _ := strings.Cut(http.DetectContentType(start), ";")
	kind, _, err := mime.ParseMediaType(declared)
	if slices.Contains(images, found) || err != nil || !strings.Contains(kind, "/") || kind == "application/octet-stream" {
		return found
	}
	if slices.Contains(images, kind) || len(kind) > 100 || !utf8.ValidString(kind) {
		return "application/octet-stream"
	}
	return kind
}

// cleanName keeps the last part of a path, without characters that can't be seen
// and mislead. The result has at most 255 characters and keeps its extension.
func cleanName(name string) string {
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	name = strings.TrimSpace(strings.Map(func(c rune) rune {
		if unicode.IsControl(c) || unicode.Is(unicode.Bidi_Control, c) {
			return -1
		}
		return c
	}, strings.ToValidUTF8(name, "")))
	if name == "" {
		return "file"
	}
	if all := []rune(name); len(all) > 255 {
		end := []rune{}
		if dot := strings.LastIndex(name, "."); dot > 0 {
			if e := []rune(name[dot:]); len(e) <= 20 {
				end = e
			}
		}
		return string(all[:255-len(end)]) + string(end)
	}
	return name
}
