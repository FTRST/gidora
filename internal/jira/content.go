package jira

import (
	"bytes"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/metadata"
)

func shorten(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return strings.TrimSpace(string([]rune(s)[:n]))
}

func typeLabel(name string) string {
	parts := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if len(parts) == 0 {
		parts = []string{"unknown"}
	}
	return shorten("jira-type-"+strings.Join(parts, "-"), 255)
}

func timestamp(s string) (time.Time, error) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05-0700"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, invalid
}

func historyDate(raw json.RawMessage) (time.Time, error) {
	if ms, err := strconv.ParseInt(string(raw), 10, 64); err == nil {
		return time.UnixMilli(ms), nil
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return time.Time{}, invalid
	}
	return timestamp(s)
}

func original(raw json.RawMessage) ([]byte, error) {
	var obj map[string]json.RawMessage
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil || json.Unmarshal(obj["fields"], &fields) != nil {
		return nil, invalid
	}
	delete(obj, "renderedFields")
	delete(obj, "changelog")
	delete(fields, "comment")
	if data := fields["worklog"]; len(data) > 0 && string(data) != "null" {
		var log map[string]json.RawMessage
		if json.Unmarshal(data, &log) != nil {
			return nil, invalid
		}
		if data := log["worklogs"]; len(data) > 0 {
			var entries []json.RawMessage
			if json.Unmarshal(data, &entries) != nil {
				return nil, invalid
			}
			entries = slices.DeleteFunc(entries, func(raw json.RawMessage) bool {
				var item struct{ Visibility *struct{} }
				return json.Unmarshal(raw, &item) != nil || item.Visibility != nil
			})
			log["worklogs"], _ = json.Marshal(entries)
			fields["worklog"], _ = json.Marshal(log)
		}
	}
	obj["fields"], _ = json.Marshal(fields)
	return json.Marshal(obj)
}

func (p *importProject) documentText(raw json.RawMessage, comment bool) []byte {
	var doc any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	message, _ := issues.InspectDocument(raw)
	if decoder.Decode(&doc) != nil {
		message = "invalid"
	}
	var text strings.Builder
	var visit func(any)
	visit = func(value any) {
		n, _ := value.(map[string]any)
		if s, ok := value.(string); ok {
			text.WriteString(s)
		}
		if s, ok := n["text"].(string); ok {
			text.WriteString(s)
		}
		if n["type"] == "mention" {
			attrs, _ := n["attrs"].(map[string]any)
			id, _ := attrs["id"].(string)
			if mapped := p.accounts[id]; mapped != "" {
				attrs["id"] = mapped
			}
			if name, ok := attrs["text"].(string); ok {
				text.WriteString(name)
			}
		}
		if n["type"] == "media" {
			attrs, _ := n["attrs"].(map[string]any)
			if alt, ok := attrs["alt"].(string); ok {
				text.WriteString(alt + "\n")
			}
		}
		if marks, ok := n["marks"].([]any); ok {
			n["marks"] = slices.DeleteFunc(marks, func(value any) bool {
				mark, _ := value.(map[string]any)
				attrs, _ := mark["attrs"].(map[string]any)
				href, _ := attrs["href"].(string)
				return mark["type"] == "link" && !issues.SafeLink(href)
			})
		}
		children, _ := n["content"].([]any)
		for _, child := range children {
			visit(child)
		}
		if n["type"] == "paragraph" || n["type"] == "hardBreak" {
			text.WriteByte('\n')
		}
	}
	visit(doc)
	// Jira doesn't say which file a picture is. Its ID mustn't look like one of ours.
	issues.EachMedia(doc, func(attrs map[string]any) {
		if id, ok := attrs["id"].(string); ok && fileID.MatchString(id) {
			attrs["id"] = "jira-" + id
		}
	})
	if message == "" {
		data, err := json.Marshal(doc)
		if err == nil && issues.CheckDocument(data) == "" {
			return data
		}
	}
	note := "\n[The original is kept in the database.]"
	if comment {
		note = "\n[See the original comment in Jira.]"
	}
	plain := shorten(strings.TrimSpace(text.String()), issues.MaxTextLength-utf8.RuneCountInString(note)) + note
	data, _ := json.Marshal(plain)
	return []byte(`{"type":"doc","version":1,"content":[{"type":"paragraph","content":[{"type":"text","text":` + string(data) + `}]}]}`)
}

func (p *importProject) comments(b *pgx.Batch, i *pageIssue) error {
	for _, c := range i.comments {
		created, err := timestamp(c.Created)
		if err != nil {
			return err
		}
		var edited *time.Time
		if c.Updated != "" {
			updated, err := timestamp(c.Updated)
			if err != nil {
				return err
			}
			if !updated.Equal(created) {
				edited = &updated
			}
		}
		var kind, id *string
		if c.Visibility != nil {
			kind, id = &c.Visibility.Type, new(p.limits.of(c.Visibility))
		}
		// If the role or group was just deleted, only the author can read it.
		b.Queue(`INSERT INTO comments(issue_id,author_account_id,body,created_at,edited_at,visibility,role_id,group_id)
 SELECT i.id,$2,$3,$4,$5,$7,(SELECT id FROM roles WHERE $7='role' AND id::text=$8),(SELECT id FROM groups WHERE $7='group' AND id::text=$8)
 FROM issues i WHERE i.id=$1 AND `+access.VisibleIssue("i", "$6"),
			i.local, p.author(i.Key, "comment author", c.Author.AccountID), p.documentText(c.Body, true), created, edited, p.admin, kind, id)
	}
	return nil
}

func (p *importProject) historyID(field, id, text string) string {
	var list []metadata.Entry
	switch field {
	case "status":
		if st, ok := p.mapped[id]; ok {
			return strconv.Itoa(st.ID)
		}
		var match int
		for remote, st := range p.mapped {
			if strings.EqualFold(p.statuses[remote].Name, text) && text != "" {
				if match != 0 && match != st.ID {
					return ""
				}
				match = st.ID
			}
		}
		if match != 0 {
			return strconv.Itoa(match)
		}
	case "assignee", "reporter":
		return p.accounts[id]
	case "issuetype":
		if t, ok := metadata.FindType(p.types, "", text); ok {
			return strconv.Itoa(t.ID)
		}
		return ""
	case "priority":
		if p, ok := metadata.FindPriority(p.priorities, "", text); ok {
			return strconv.Itoa(p.ID)
		}
		return ""
	case "resolution":
		if r, ok := metadata.FindResolution(p.resolutions, "", text); ok {
			return strconv.Itoa(r.ID)
		}
		return ""
	case "security":
		if id != "" && p.level != 0 {
			return strconv.FormatInt(p.level, 10)
		}
	}
	if e, ok := metadata.Find(list, "", text); ok {
		return strconv.Itoa(e.ID)
	}
	return ""
}

func (p *importProject) changes(b *pgx.Batch, i *pageIssue) error {
	type entry struct {
		at     time.Time
		author string
		items  []issues.Change
	}
	var entries []entry
	for _, h := range i.history {
		var items []issues.Change
		for _, item := range h.Items {
			if item.custom != nil {
				items = append(items, *item.custom)
				continue
			}
			field := item.key()
			switch field {
			case "Attachment", "attachment":
				// History reads hide this marker until local file IDs are known.
				items = append(items, issues.Change{Field: "attachment", FieldID: "jira_attachment", From: item.From, To: item.To, FromText: item.FromString, ToText: item.ToString})
			case "description":
				items = append(items, issues.Change{Field: field})
			case "summary", "labels", "duedate", "issuetype", "priority", "status", "resolution", "security", "assignee", "reporter":
				from, to := item.FromString, item.ToString
				if from == "" {
					from = item.From
				}
				if to == "" {
					to = item.To
				}
				items = append(items, issues.Change{Field: field, From: p.historyID(field, item.From, from), To: p.historyID(field, item.To, to), FromText: from, ToText: to})
			}
		}
		if len(items) == 0 {
			p.add(behind, "History entries without supported fields", 1, i.Key)
			continue
		}
		at, err := historyDate(h.Created)
		if err != nil {
			return err
		}
		entries = append(entries, entry{at, p.author(i.Key, "history author", h.Author.AccountID), items})
	}
	slices.SortStableFunc(entries, func(a, b entry) int { return a.at.Compare(b.at) })
	for _, e := range entries {
		b.Queue(`INSERT INTO issue_changes(issue_id,author_account_id,created_at,items)
 SELECT i.id,$2,$3,$4 FROM issues i WHERE i.id=$1 AND `+access.VisibleIssue("i", "$5"), i.local, e.author, e.at, e.items, p.admin)
	}
	return nil
}
