package issues

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"

	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
)

// The same for a file of another issue as for none, so that nobody learns which
// files exist.
const badPicture = "A picture must be a PNG, JPEG or GIF file of this issue. Add the file to the issue first."

// EachMedia calls do with the attributes of each picture or other file in a
// document. They are the document's own and can be changed. It takes names
// exactly as they are written, unlike the types that encoding/json fills.
func EachMedia(doc any, do func(attrs map[string]any)) {
	n, _ := doc.(map[string]any)
	if n["type"] == "media" || n["type"] == "mediaInline" {
		attrs, _ := n["attrs"].(map[string]any)
		do(attrs)
	}
	children, _ := n["content"].([]any)
	for _, child := range children {
		EachMedia(child, do)
	}
}

// media returns what the pictures in a document point to, with the ID if it can
// be one of ours, and otherwise 0.
func media(raw json.RawMessage) map[string]int64 {
	found := map[string]int64{}
	var doc any
	if len(raw) == 0 || json.Unmarshal(raw, &doc) != nil {
		return found
	}
	EachMedia(doc, func(attrs map[string]any) {
		text, _ := attrs["id"].(string)
		id, err := strconv.ParseInt(text, 10, 64)
		if err != nil || strconv.FormatInt(id, 10) != text || attrs["type"] != "file" {
			id = 0
		}
		found[fmt.Sprintf("%#v", []any{attrs["type"], attrs["id"], attrs["url"]})] = id
	})
	return found
}

// CheckPictures refuses pictures that aren't files of the issue. Those that the
// text had before are fine, even if their file is gone. The caller has locked
// the issue. A refusal is an error of field.
func CheckPictures(ctx context.Context, db metadata.Querier, viewer auth.User, issueID int64, field string, doc, before json.RawMessage) error {
	var ids []int64
	old := media(before)
	for key, id := range media(doc) {
		if _, had := old[key]; !had {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	files, err := Attachments(ctx, db, viewer, "AND a.id = ANY($2) AND a.issue_id = $3 AND a.mime_type = ANY($4)", ids, issueID, PictureTypes)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if !slices.ContainsFunc(files, func(a Attachment) bool { return a.ID == id }) {
			return httpapi.Invalid(map[string]string{field: badPicture})
		}
	}
	return nil
}
