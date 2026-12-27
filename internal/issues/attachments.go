package issues

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/metadata"
)

// Attachment is a file on an issue, without its content.
type Attachment struct {
	ID, IssueID, ProjectID int64
	Author, Filename, Type string
	Size                   int64
	Created                time.Time
	// StorageKey names the object that holds the file. It is empty while the
	// file's pieces are in the database.
	StorageKey string
}

// Attachments returns the complete files that viewer can see. rest continues the
// WHERE clause, and its own arguments start at $2.
func Attachments(ctx context.Context, db metadata.Querier, viewer auth.User, rest string, args ...any) ([]Attachment, error) {
	rows, err := db.Query(ctx, `SELECT a.id, a.issue_id, i.project_id, a.author_account_id, a.filename, a.mime_type, a.size, a.created_at, coalesce(a.storage_key, '')
		FROM attachments a JOIN issues i ON i.id = a.issue_id
		WHERE a.created_at IS NOT NULL AND `+access.VisibleIssue("i", "$1")+` `+rest, append([]any{viewer.AccountID}, args...)...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Attachment])
}

// API returns the file in the API's format.
func (a Attachment) API(origin string, author *api.User) map[string]any {
	const path = "/rest/api/3/attachment/"
	id := strconv.FormatInt(a.ID, 10)
	out := map[string]any{
		"self": origin + path + id, "id": id, "filename": a.Filename, "author": author,
		"created": a.Created.UTC().Format(TimeFormat), "size": a.Size, "mimeType": a.Type,
		"content": fmt.Sprintf("%s%scontent/%s", origin, path, id),
	}
	if slices.Contains(PictureTypes, a.Type) {
		out["thumbnail"] = fmt.Sprintf("%s%sthumbnail/%s", origin, path, id)
	}
	return out
}

// PictureTypes are the types of files that have previews and can be in texts.
// The server gave a file one of them because of its content.
var PictureTypes = []string{"image/png", "image/jpeg", "image/gif"}
