package issues

import (
	"encoding/json"
	"maps"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	MaxTextLength = 32767
	maxTextDepth  = 50
)

type node struct {
	Type    string          `json:"type"`
	Version json.RawMessage `json:"version"`
	Text    *string         `json:"text"`
	Content []node          `json:"content"`
	Marks   []struct {
		Type  string `json:"type"`
		Attrs struct {
			Href string `json:"href"`
		} `json:"attrs"`
	} `json:"marks"`
}

const badDocument = `Use a document: an object with type "doc", version 1 and content.`

// CheckDocument returns what is wrong with a rich text document, if anything.
// Kinds of content that Gidora doesn't know are fine: they are stored
// unchanged, and the web app shows a placeholder.
func CheckDocument(raw json.RawMessage) string {
	message, unsafe := InspectDocument(raw)
	if unsafe > 0 {
		return "Links must start with http://, https://, mailto: or tel:, or stay on this site."
	}
	return message
}

// InspectDocument reports structural and length errors separately from unsafe links.
func InspectDocument(raw json.RawMessage) (string, int) {
	var doc node
	if err := json.Unmarshal(raw, &doc); err != nil || doc.Type != "doc" || string(doc.Version) != "1" || doc.Content == nil {
		return badDocument, 0
	}
	length, unsafe := 0, 0
	var check func(nodes []node, depth int) string
	check = func(nodes []node, depth int) string {
		if depth > maxTextDepth {
			return "The text is nested too deeply."
		}
		for _, n := range nodes {
			if n.Type == "" || n.Type == "text" && (n.Text == nil || *n.Text == "") {
				return badDocument
			}
			if n.Text != nil {
				length += utf8.RuneCountInString(*n.Text)
			}
			for _, mark := range n.Marks {
				if mark.Type == "link" && !SafeLink(mark.Attrs.Href) {
					unsafe++
				}
			}
			if message := check(n.Content, depth+1); message != "" {
				return message
			}
		}
		return ""
	}
	if message := check(doc.Content, 1); message != "" {
		return message, unsafe
	}
	if length > MaxTextLength {
		return "The text can have at most 32767 characters.", unsafe
	}
	return "", unsafe
}

// PlainDocument turns text into a document, or null if it is blank. Blank lines
// separate paragraphs. Wiki markup stays as it was typed.
func PlainDocument(text string) json.RawMessage {
	paragraphs := []any{}
	var lines []any
	end := func() {
		if len(lines) > 0 {
			paragraphs = append(paragraphs, map[string]any{"type": "paragraph", "content": lines})
		}
		lines = nil
	}
	for line := range strings.SplitSeq(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			end()
			continue
		}
		if len(lines) > 0 {
			lines = append(lines, map[string]any{"type": "hardBreak"})
		}
		lines = append(lines, map[string]any{"type": "text", "text": line})
	}
	end()
	if len(paragraphs) == 0 {
		return json.RawMessage("null")
	}
	out, _ := json.Marshal(map[string]any{"type": "doc", "version": 1, "content": paragraphs})
	return out
}

// appendDocument adds the content of one document to the end of another. It keeps
// what it doesn't know.
func appendDocument(doc, more json.RawMessage) json.RawMessage {
	if len(doc) == 0 {
		return more
	}
	var a map[string]json.RawMessage
	var b struct {
		Content []json.RawMessage `json:"content"`
	}
	var content []json.RawMessage
	if json.Unmarshal(doc, &a) != nil || json.Unmarshal(a["content"], &content) != nil || json.Unmarshal(more, &b) != nil {
		return nil // not a document, so nothing takes it
	}
	a["content"], _ = json.Marshal(append(content, b.Content...))
	out, _ := json.Marshal(a)
	return out
}

// Mentioned returns the IDs that a document mentions and before doesn't. Each
// is of a person or of a group: notifications.Send looks up which.
func Mentioned(doc, before json.RawMessage) []string {
	old := mentions(before)
	return slices.DeleteFunc(mentions(doc), func(id string) bool { return slices.Contains(old, id) })
}

// mentions returns the IDs of the people and groups in a document that
// CheckDocument accepted.
func mentions(raw json.RawMessage) []string {
	type part struct {
		Type    string          `json:"type"`
		Attrs   json.RawMessage `json:"attrs"`
		Content []part          `json:"content"`
	}
	var doc part
	if len(raw) == 0 || json.Unmarshal(raw, &doc) != nil {
		return nil
	}
	seen := map[string]bool{}
	var read func([]part)
	read = func(parts []part) {
		for _, p := range parts {
			var person struct {
				ID string `json:"id"`
			}
			if p.Type == "mention" && json.Unmarshal(p.Attrs, &person) == nil && person.ID != "" {
				seen[person.ID] = true
			}
			read(p.Content)
		}
	}
	read(doc.Content)
	return slices.Sorted(maps.Keys(seen))
}

// SafeLink refuses addresses that would run a script when clicked.
func SafeLink(href string) bool {
	u, err := url.Parse(href)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "", "http", "https", "mailto", "tel":
		return true
	}
	return false
}
