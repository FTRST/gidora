package issues

import (
	"encoding/json"
	"net/url"
	"strings"
	"unicode/utf8"
)

const (
	maxTextLength = 32767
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

// checkDocument returns what is wrong with a rich text document, if anything.
// Kinds of content that Gidora doesn't know are fine: they are stored
// unchanged, and the web app shows a placeholder.
func checkDocument(raw json.RawMessage) string {
	var doc node
	if err := json.Unmarshal(raw, &doc); err != nil || doc.Type != "doc" || string(doc.Version) != "1" || doc.Content == nil {
		return badDocument
	}
	length := 0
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
				if mark.Type == "link" && !safeLink(mark.Attrs.Href) {
					return "Links must start with http://, https://, mailto: or tel:, or stay on this site."
				}
			}
			if message := check(n.Content, depth+1); message != "" {
				return message
			}
		}
		return ""
	}
	if message := check(doc.Content, 1); message != "" {
		return message
	}
	if length > maxTextLength {
		return "The text can have at most 32767 characters."
	}
	return ""
}

// safeLink refuses addresses that would run a script when clicked.
func safeLink(href string) bool {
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
