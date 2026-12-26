package issues

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/auth"
)

// Comment is a comment that was just added.
type Comment struct {
	ID      int64
	Body    json.RawMessage
	Created time.Time
}

// ReadComment returns the text of a new comment, or what is wrong by field.
// Everything else is refused: a comment whose visibility was dropped would be
// shown to too many.
func ReadComment(in map[string]json.RawMessage) (json.RawMessage, map[string]string) {
	errs := map[string]string{}
	for name, value := range in {
		switch {
		case name == "body" || string(value) == "null":
		case name == "visibility":
			errs[name] = "Comments can't be limited to a group or role. Everyone who can see the issue can read them."
		default:
			errs[name] = "This field doesn't exist or can't be set."
		}
	}
	body := in["body"]
	if body == nil || string(body) == "null" {
		errs["body"] = "Enter a comment."
	} else if message := CheckDocument(body); message != "" {
		errs["body"] = message
	} else if emptyComment(body) {
		errs["body"] = "Enter a comment."
	}
	return body, errs
}

// emptyComment reports whether a document has nothing but blank paragraphs.
func emptyComment(body json.RawMessage) bool {
	var doc struct {
		Content []struct {
			Type    string `json:"type"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"content"`
	}
	if json.Unmarshal(body, &doc) != nil {
		return false
	}
	for _, block := range doc.Content {
		if block.Type != "paragraph" {
			return false
		}
		for _, part := range block.Content {
			if part.Type != "hardBreak" && (part.Type != "text" || strings.TrimSpace(part.Text) != "") {
				return false
			}
		}
	}
	return true
}

// commentToAdd reads the operations on comments in a move: one addition.
func commentToAdd(operations []map[string]json.RawMessage) (json.RawMessage, string) {
	if len(operations) != 1 || operations[0]["add"] == nil {
		return nil, "Add one comment. Moves can't change or remove comments."
	}
	var in map[string]json.RawMessage
	if json.Unmarshal(operations[0]["add"], &in) != nil {
		return nil, "Enter a comment."
	}
	body, errs := ReadComment(in)
	for _, name := range []string{"visibility", "body"} {
		if errs[name] != "" {
			return nil, errs[name]
		}
	}
	for name := range errs {
		return nil, "A comment has only a body, not " + name + "."
	}
	return body, ""
}

// AddComment stores a comment on an issue that the transaction has locked. The
// caller checks the permission, and adds watchers and notifications.
func AddComment(ctx context.Context, tx pgx.Tx, u auth.User, issueID int64, body json.RawMessage) (c Comment, err error) {
	err = tx.QueryRow(ctx, `INSERT INTO comments (issue_id, author_account_id, body, created_at)
		SELECT id, $2, $3, clock_timestamp() FROM issues
		WHERE id = $1 AND `+access.VisibleIssue("issues", "$2")+` RETURNING id, body, created_at`, issueID, u.AccountID, body).Scan(&c.ID, &c.Body, &c.Created)
	return c, err
}
