package demo

import (
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/metadata"
)

const (
	ada    = "ada@example.com"
	mei    = "mei@example.com"
	noam   = "noam@example.com"
	greta  = "greta@example.com"
	elodie = "elodie@example.com"
	caio   = "caio@example.com"
)

// Everyone and everything here is invented.
var people = []auth.User{
	{Email: ada, DisplayName: "Ada Bello", Administrator: true},
	{Email: mei, DisplayName: "Mei Tanaka"},
	{Email: noam, DisplayName: "נועם לוי"},
	{Email: greta, DisplayName: "Greta Lindner"},
	{Email: elodie, DisplayName: "Élodie Marchand"},
	{Email: caio, DisplayName: "Caio Nogueira"},
}

// People returns the accounts that Load adds.
func People() []auth.User { return people }

type project struct {
	key, name, description, lead string
	members                      []string
	components                   []component
	versions                     []version
	issues                       []issue
	links                        []relation
}

// component is a part of a project. Its new issues go to the lead.
type component struct{ name, description, lead string }

// version is something that a project ships. The days count from today, and 0 is no date.
type version struct {
	name, description string
	start, release    int
	released          bool
}

// relation links two issues of a project by number. The first one blocks the other.
type relation struct {
	from int
	kind string // ID
	to   int
}

const blocks, relates = "1", "3"

// issue is a To Do of medium priority unless it says otherwise.
type issue struct {
	kind, summary      string
	level              int               // of an epic or a sub-task, in place of its kind
	parent             int               // number of an earlier issue, for a sub-task
	epicOf             []int             // numbers of earlier issues
	status             metadata.Category // of the first status that has it
	priority           string
	reporter, assignee string
	due                int // days from today, or 0 for no due date
	labels, components []string
	affects, fixedIn   []string // versions
	text               []object
	backlog            bool
	comments           []comment
}

type comment struct {
	author string
	text   []object
}

// The rest builds rich text in the format of the API.
type object map[string]any

func text(s string) object   { return object{"type": "text", "text": s} }
func strong(s string) object { return marked(s, object{"type": "strong"}) }
func em(s string) object     { return marked(s, object{"type": "em"}) }
func strike(s string) object { return marked(s, object{"type": "strike"}) }
func code(s string) object   { return marked(s, object{"type": "code"}) }
func link(s, href string) object {
	return marked(s, object{"type": "link", "attrs": object{"href": href}})
}

func marked(s string, mark object) object {
	return object{"type": "text", "text": s, "marks": []object{mark}}
}

func p(content ...object) object     { return object{"type": "paragraph", "content": content} }
func quote(content ...object) object { return object{"type": "blockquote", "content": content} }

func heading(s string) object {
	return object{"type": "heading", "attrs": object{"level": 2}, "content": []object{text(s)}}
}

func codeBlock(s string) object {
	return object{"type": "codeBlock", "content": []object{text(s)}}
}

func bullets(lines ...string) object { return list("bulletList", lines) }
func steps(lines ...string) object   { return list("orderedList", lines) }

func list(kind string, lines []string) object {
	items := make([]object, len(lines))
	for i, line := range lines {
		items[i] = object{"type": "listItem", "content": []object{p(text(line))}}
	}
	return object{"type": kind, "content": items}
}
