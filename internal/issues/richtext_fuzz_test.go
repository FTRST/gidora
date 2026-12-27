package issues

import (
	"encoding/json"
	"strings"
	"testing"
)

func FuzzDocument(f *testing.F) {
	for _, text := range []string{
		`null`, `{"type":"doc","version":1,"content":[]}`,
		`{"type":"doc","version":1,"content":[{"type":"text","text":"x","marks":[{"type":"link","attrs":{"href":"JavaScript:alert(1)"}}]}]}`,
		`{"type":"doc","version":1,"content":[{"type":"text","text":"x","marks":[{"type":"link","attrs":{"href":" java\tscript:alert(1)"}}]}]}`,
		`{"type":"doc","version":1,"content":` + strings.Repeat(`[{"content":`, 60) + `[]` + strings.Repeat(`}]`, 60) + `}`,
	} {
		f.Add(text)
	}
	f.Fuzz(func(t *testing.T, text string) {
		if CheckDocument(json.RawMessage(text)) != "" {
			return
		}
		var doc node
		if err := json.Unmarshal([]byte(text), &doc); err != nil {
			t.Fatal(err)
		}
		var look func([]node)
		look = func(nodes []node) {
			for _, n := range nodes {
				for _, m := range n.Marks {
					// As a browser reads it: without spaces and control characters.
					href := strings.Map(func(r rune) rune {
						if r <= ' ' {
							return -1
						}
						return r
					}, strings.ToLower(m.Attrs.Href))
					if m.Type == "link" && (strings.HasPrefix(href, "javascript:") || strings.HasPrefix(href, "data:") || strings.HasPrefix(href, "vbscript:")) {
						t.Fatalf("allowed the link %q", m.Attrs.Href)
					}
				}
				look(n.Content)
			}
		}
		look(doc.Content)
	})
}
