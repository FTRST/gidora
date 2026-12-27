package mail

import (
	"encoding/json"
	"html"
	"html/template"
	"regexp"
	"strings"
	"sync"
	"unicode"

	"github.com/occupysaas/gidora/web/src/locales"
)

const fallback = "en"

// catalogs has the messages of each language by key.
var catalogs = sync.OnceValue(func() map[string]map[string]string {
	files, err := locales.Files.ReadDir(".")
	if err != nil {
		panic(err) // the files are part of the program
	}
	all := map[string]map[string]string{}
	for _, f := range files {
		data, err := locales.Files.ReadFile(f.Name())
		messages := map[string]string{}
		if err == nil {
			err = json.Unmarshal(data, &messages)
		}
		if err != nil {
			panic(err)
		}
		all[strings.TrimSuffix(f.Name(), ".json")] = messages
	}
	return all
})

// Known says whether there are translations for a language, such as pt-BR.
func Known(language string) bool {
	_, ok := catalogs()[language]
	return ok
}

// Translate returns the message for key, in English if there is no such language.
func Translate(language, key string) string {
	if !Known(language) {
		language = fallback
	}
	return catalogs()[language][key]
}

func direction(language string) string {
	if language == "he" {
		return "rtl"
	}
	return "ltr"
}

// Phrase is a message in the reader's language with Values in its {places}.
type Phrase struct {
	Key    string
	Values map[string]string
}

var place = regexp.MustCompile(`\{\w+\}`)

func (p Phrase) fill(language string, words, value func(string) string) string {
	text := Translate(language, p.Key)
	var out strings.Builder
	end := 0
	for _, at := range place.FindAllStringIndex(text, -1) {
		out.WriteString(words(text[end:at[0]]))
		out.WriteString(value(clean(p.Values[text[at[0]+1:at[1]-1]])))
		end = at[1]
	}
	out.WriteString(words(text[end:]))
	return out.String()
}

func (p Phrase) text(language string) string {
	same := func(s string) string { return s }
	value := same
	if direction(language) == "rtl" {
		// Keeps a left-to-right name from reordering the words around it.
		value = func(s string) string { return "\u2068" + s + "\u2069" }
	}
	return p.fill(language, same, value)
}

func (p Phrase) html(language string) string {
	return p.fill(language, html.EscapeString, func(s string) string { return "<bdi>" + html.EscapeString(s) + "</bdi>" })
}

// quote puts mark before each line of what someone wrote, as a reply by email
// does with the message it answers.
func quote(text, mark string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(mark+line, " ")
	}
	return strings.Join(lines, "\n")
}

// quoteHTML keeps the line breaks, and breaks a long word or address rather
// than leave the frame. The language is the writer's and not the reader's, so
// the direction comes from the text itself.
func quoteHTML(text string) template.HTML {
	if text == "" {
		return ""
	}
	const style = "margin:8px 0;padding:8px 16px;border:1px solid #767676;white-space:pre-wrap;overflow-wrap:anywhere"
	return template.HTML(`<blockquote dir="auto" style="` + style + `">` +
		strings.ReplaceAll(html.EscapeString(text), "\n", "<br>") + `</blockquote>`)
}

// clean puts text that people chose on one line. A line break in a header
// could otherwise begin another header.
func clean(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, s))
}
