package attachments

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
)

const previewTime = 20 * time.Second

var noThumbnail = httpapi.Fail(http.StatusNotFound, "This file has no thumbnail.")

// box reads the largest size that r accepts.
func box(q url.Values) (width, height int, err error) {
	read := func(name string) int {
		if !q.Has(name) {
			return largeSide
		}
		n, bad := strconv.ParseInt(q.Get(name), 10, 32)
		if bad != nil || n < 1 {
			err = httpapi.Fail(http.StatusBadRequest, name+" must be a number of pixels.")
		}
		return min(int(n), largeSide)
	}
	if !q.Has("width") && !q.Has("height") {
		return smallSide, smallSide, nil
	}
	width, height = read("width"), read("height")
	return width, height, err
}

// thumbnail sends a small copy of a picture. The first request makes it.
func (s *Service) thumbnail(w http.ResponseWriter, r *http.Request, u auth.User) error {
	width, height, err := box(r.URL.Query())
	if err != nil {
		return err
	}
	a, err := s.find(r, u)
	if err != nil {
		return err
	}
	if !slices.Contains(issues.PictureTypes, a.Type) {
		return noThumbnail
	}
	kind, data, err := s.preview(r.Context(), u, a, width > smallSide || height > smallSide)
	if err != nil {
		return err
	}
	if data == nil {
		return noThumbnail
	}
	if data, err = s.shrinkMore(r.Context(), kind, data, width, height); err != nil {
		return err
	}
	careful(w.Header(), kind, fmt.Sprintf("%d-%dx%d", a.ID, width, height))
	w.Header().Set("Content-Disposition", "inline")
	http.ServeContent(w, r, "", a.Created, bytes.NewReader(data))
	return nil
}

// reserve waits for a place among the pictures that are decoded now.
func (s *Service) reserve(ctx context.Context) (release func(), err error) {
	select {
	case s.making <- struct{}{}:
		return func() { <-s.making }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// preview returns the stored copy of a picture, and makes it if there is none.
// data is nil if none can be made.
func (s *Service) preview(ctx context.Context, u auth.User, a issues.Attachment, large bool) (kind string, data []byte, err error) {
	kind, data, err = s.stored(ctx, u, a.ID, large)
	if !errors.Is(err, pgx.ErrNoRows) {
		return kind, data, err
	}
	release, err := s.reserve(ctx)
	if err != nil {
		return "", nil, err
	}
	defer release()
	// Someone else may have made it while this request was waiting.
	kind, data, err = s.stored(ctx, u, a.ID, large)
	if !errors.Is(err, pgx.ErrNoRows) {
		return kind, data, err
	}
	// Goes on if the reader leaves, so that no picture is started again and again.
	ctx = context.WithoutCancel(ctx)
	limited, cancel := context.WithTimeout(ctx, previewTime)
	defer cancel()
	kind, small, big, err := makePreview(limited, &file{ctx: limited, db: s.DB, store: s.Store, viewer: u.AccountID, id: a.ID, size: a.Size, key: a.StorageKey, held: -1})
	if err != nil && !errors.Is(err, errNoPreview) {
		if errors.Is(err, pgx.ErrNoRows) {
			err = errNotFound // deleted or hidden meanwhile
		}
		return "", nil, err
	}
	tag, err := s.DB.Exec(ctx, `INSERT INTO attachment_previews (attachment_id, mime_type, small, large)
		SELECT a.id, nullif($2, ''), $3, $4 FROM attachments a JOIN issues i ON i.id = a.issue_id
		WHERE a.id = $1 AND `+access.VisibleIssue("i", "$5")+` ON CONFLICT (attachment_id) DO UPDATE SET mime_type = excluded.mime_type`,
		a.ID, kind, small, big, u.AccountID)
	if gone(err) || err == nil && tag.RowsAffected() == 0 {
		return "", nil, errNotFound
	}
	if large {
		small = big
	}
	return kind, small, err
}

func (s *Service) stored(ctx context.Context, u auth.User, id int64, large bool) (kind string, data []byte, err error) {
	err = s.DB.QueryRow(ctx, `SELECT coalesce(p.mime_type, ''), CASE WHEN $3 THEN p.large ELSE p.small END
		FROM attachment_previews p JOIN attachments a ON a.id = p.attachment_id JOIN issues i ON i.id = a.issue_id
		WHERE a.id = $1 AND `+access.VisibleIssue("i", "$2"), id, u.AccountID, large).Scan(&kind, &data)
	return kind, data, err
}

// shrinkMore makes a stored copy fit into a box of an unusual size.
func (s *Service) shrinkMore(ctx context.Context, kind string, data []byte, width, height int) ([]byte, error) {
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= width && config.Height <= height {
		return data, err
	}
	release, err := s.reserve(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	picture, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return encode(shrink(picture, width, height), kind)
}
