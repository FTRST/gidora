package jql

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/fields"
)

const (
	maxDepth  = 50
	maxValues = 1000
)

type Catalog struct {
	canSeeMembers bool
	byName        map[string][]string
	custom        map[Field]fields.Field
}

func NewCatalog(all []fields.Field, administrator bool) Catalog {
	c := Catalog{access.Administer.Allows(administrator, nil), map[string][]string{}, map[Field]fields.Field{}}
	for _, f := range all {
		id := "cf[" + strconv.FormatInt(f.ID, 10) + "]"
		name := strings.ToLower(f.Name)
		c.byName[name] = append(c.byName[name], id)
		c.custom[Field(id)] = f
	}
	return c
}

type parser struct {
	Catalog
	tokens []token
}

func (p *parser) peek() token { return p.tokens[0] }

func (p *parser) take() token {
	t := p.peek()
	if t.kind != end {
		p.tokens = p.tokens[1:]
	}
	return t
}

func (p *parser) accept(s string) bool {
	if !p.peek().is(s) {
		return false
	}
	p.take()
	return true
}

// Parse returns a positioned *Error for an invalid query.
func Parse(input string) (*Query, error) {
	return Catalog{canSeeMembers: true}.Parse(input)
}

func (c Catalog) Parse(input string) (*Query, error) {
	tokens, err := lex(input)
	if err != nil {
		return nil, err
	}
	p := parser{c, tokens}
	q := &Query{Custom: c.custom}
	if p.peek().kind != end && !p.peek().is("ORDER") {
		q.Where, err = p.expr(0, 1)
		if err != nil {
			return nil, err
		}
	}
	if p.accept("ORDER") {
		if !p.accept("BY") {
			return nil, p.peek().pos.errorf("expected BY after ORDER")
		}
		for {
			pos := p.peek().pos
			field, err := p.field()
			if err != nil {
				return nil, err
			}
			if f := c.custom[field]; field == "attachments" || f.Multiple() || f.Kind == "textarea" {
				return nil, pos.errorf("cannot sort by %s, choose a single value other than long text", field)
			}
			if field == "text" {
				return nil, pos.errorf("expected a single field to sort by, such as summary")
			}
			desc := p.accept("DESC")
			if !desc {
				p.accept("ASC")
			}
			q.OrderBy = append(q.OrderBy, Sort{pos, field, desc})
			if !p.accept(",") {
				break
			}
		}
		if p.peek().kind != end {
			return nil, p.peek().pos.errorf("expected ASC, DESC, a comma or the end of the query")
		}
	}
	if p.peek().kind != end {
		return nil, p.peek().pos.errorf("expected AND, OR, ORDER BY or the end of the query")
	}
	return q, nil
}

func precedence(op Operator) int {
	switch op {
	case Or:
		return 1
	case And:
		return 2
	case Not:
		return 3
	}
	return 4
}

func (p *parser) expr(depth, min int) (*Expr, error) {
	left, err := p.term(depth)
	if err != nil {
		return nil, err
	}
	for {
		t := p.peek()
		var op Operator
		switch {
		case t.is("AND"), t.is("&&"):
			op = And
		case t.is("OR"), t.is("||"):
			op = Or
		default:
			return left, nil
		}
		if precedence(op) < min {
			return left, nil
		}
		p.take()
		right, err := p.expr(depth, precedence(op)+1)
		if err != nil {
			return nil, err
		}
		left = &Expr{Pos: t.pos, OpPos: t.pos, Op: op, Left: left, Right: right}
	}
}

func (p *parser) term(depth int) (*Expr, error) {
	t := p.peek()
	if t.is("(") || t.is("NOT") || t.is("!") {
		if depth == maxDepth {
			return nil, t.pos.errorf("use at most %d levels of parentheses and NOT", maxDepth)
		}
		if p.accept("(") {
			e, err := p.expr(depth+1, 1)
			if err != nil {
				return nil, err
			}
			if !p.accept(")") {
				return nil, p.peek().pos.errorf("expected )")
			}
			return e, nil
		}
		p.take()
		e, err := p.term(depth + 1)
		if err != nil {
			return nil, err
		}
		return &Expr{Pos: t.pos, OpPos: t.pos, Op: Not, Right: e}, nil
	}
	return p.comparison()
}

func (p *parser) comparison() (*Expr, error) {
	pos := p.peek().pos
	field, err := p.field()
	if err != nil {
		return nil, err
	}
	e := &Expr{Pos: pos, Field: field, OpPos: p.peek().pos}
	e.Op, err = p.operator(field)
	if err != nil {
		return nil, err
	}
	list := e.Op == In || e.Op == NotIn
	if list && p.peek().is("membersOf") && p.tokens[1].is("(") {
		t := p.take()
		p.take()
		if !p.person(field) {
			return nil, t.pos.errorf("use membersOf() with watcher, assignee, reporter or a custom people field")
		}
		if !p.canSeeMembers {
			return nil, t.pos.errorf("only server administrators can use membersOf()")
		}
		name := p.take()
		if !name.literal() || strings.ContainsRune(name.text, 0) || name.text == "" {
			return nil, name.pos.errorf("expected a group name")
		}
		if !p.accept(")") {
			return nil, p.peek().pos.errorf("expected ) after the group name")
		}
		e.Values = []Value{{Pos: t.pos, Kind: MembersOf, Text: name.text}}
		return e, nil
	}
	// A function can take the place of a list.
	bare := list && field == "sprint" && p.peek().kind == word && sprintFunction(p.peek().text) != "" && p.tokens[1].is("(")
	if list && !bare && !p.accept("(") {
		t := p.take()
		if t.kind == word && p.peek().is("(") {
			return nil, t.pos.errorf("function %s() is not supported in place of a list", t.text)
		}
		return nil, t.pos.errorf("expected ( before the list of values")
	}
	for {
		if len(e.Values) == maxValues {
			return nil, p.peek().pos.errorf("a list can have at most %d values", maxValues)
		}
		v, err := p.value(field, e.Op)
		if err != nil {
			return nil, err
		}
		e.Values = append(e.Values, v)
		if !list || bare || !p.accept(",") {
			break
		}
	}
	if list && !bare && !p.accept(")") {
		return nil, p.peek().pos.errorf("expected a comma or ) after the value")
	}
	return e, nil
}

var builtins = map[string]Field{
	"project": "project", "key": "key", "issuekey": "key", "issue": "key", "id": "key",
	"attachments": "attachments", "summary": "summary", "description": "description", "text": "text",
	"type": "type", "issuetype": "type", "status": "status", "statuscategory": "statusCategory",
	"priority": "priority", "resolution": "resolution", "assignee": "assignee", "reporter": "reporter", "watcher": "watcher",
	"level": "level", "labels": "labels", "sprint": "sprint", "created": "created", "createddate": "created",
	"updated": "updated", "updateddate": "updated", "duedate": "duedate", "due": "duedate",
}

func (p *parser) field() (Field, error) {
	t := p.take()
	if t.kind != word && t.kind != quoted {
		return "", t.pos.errorf("expected a field name")
	}
	name := strings.ToLower(t.text)
	if t.kind == word && p.peek().is("(") {
		return "", t.pos.errorf("function %s() is not supported as a field", t.text)
	}
	if field, ok := builtins[name]; ok {
		return field, nil
	}
	if _, ok := p.custom[Field(name)]; ok {
		return Field(name), nil
	}
	if !reservedField.MatchString(name) {
		ids := p.byName[name]
		if len(ids) == 1 {
			return Field(ids[0]), nil
		}
		if len(ids) > 1 {
			return "", t.pos.errorf("ambiguous field %q, choose from %s", t.text, strings.Join(ids, ", "))
		}
	}
	return "", t.pos.errorf("unknown field %q", t.text)
}

var reservedField = regexp.MustCompile(`^(cf\[[0-9]+\]|customfield_[0-9]+)$`)

func (p *parser) operators(field Field) []Operator {
	switch p.custom[field].Kind {
	case "textfield", "textarea":
		field = "description"
	case "float", "datepicker":
		field = "duedate"
	case "select", "multiselect", "userpicker", "multiuserpicker":
		field = "assignee"
	}
	switch field {
	case "attachments":
		return []Operator{Is, IsNot}
	case "summary", "text":
		return []Operator{Match, NotMatch}
	case "description":
		return []Operator{Match, NotMatch, Is, IsNot}
	}
	ops := []Operator{Equal, NotEqual, In, NotIn}
	switch field {
	case "key", "priority", "created", "updated", "duedate":
		ops = append(ops, Less, LessEqual, Greater, GreaterEqual)
	}
	switch field {
	case "priority", "resolution", "assignee", "reporter", "watcher", "labels", "duedate", "sprint", "level":
		ops = append(ops, Is, IsNot)
	}
	return ops
}

func (p *parser) operator(field Field) (Operator, error) {
	t := p.take()
	op := Operator(strings.ToUpper(t.text))
	switch op {
	case "WAS", "CHANGED":
		return "", t.pos.errorf("%s is not supported yet", op)
	case Not:
		if !p.accept("IN") {
			return "", p.peek().pos.errorf("expected IN after NOT")
		}
		op = NotIn
	case Is:
		if p.accept("NOT") {
			op = IsNot
		}
	}
	allowed := p.operators(field)
	if t.kind == quoted || !slices.Contains(allowed, op) {
		var names []string
		for _, name := range allowed {
			names = append(names, string(name))
		}
		return "", t.pos.errorf("expected an operator for %s (choose from %s)", field, strings.Join(names, ", "))
	}
	return op, nil
}

var (
	decimal  = regexp.MustCompile(`^[+-]?([0-9]+(\.[0-9]*)?|\.[0-9]+)([eE][+-]?[0-9]{1,3})?$`)
	number   = regexp.MustCompile(`^[+-]?[0-9]+(\.[0-9]+)?$`)
	relative = regexp.MustCompile(`^[+-]?[0-9]+[wdhm]$`)
)

func (t token) literal() bool {
	if t.kind == quoted {
		return true
	}
	switch strings.ToUpper(t.text) {
	case "AND", "OR", "NOT", "ORDER", "BY", "ASC", "DESC", "IN", "IS", "WAS", "CHANGED":
		return false
	}
	return t.kind == word && !strings.ContainsAny(t.text, ";[]{}?*%#$^\x00")
}

// sprintFunction returns the function's usual spelling, or nothing for another name.
func sprintFunction(name string) string {
	for _, f := range []string{"openSprints", "closedSprints", "futureSprints"} {
		if strings.EqualFold(f, name) {
			return f
		}
	}
	return ""
}

func (p *parser) person(field Field) bool {
	kind := p.custom[field].Kind
	return field == "assignee" || field == "reporter" || field == "watcher" || kind == "userpicker" || kind == "multiuserpicker"
}

func (p *parser) value(field Field, op Operator) (Value, error) {
	t := p.take()
	kind := p.custom[field].Kind
	v := Value{Pos: t.pos, Text: t.text}
	switch {
	case t.kind == word && field == "sprint" && sprintFunction(t.text) != "" && p.accept("("):
		if !p.accept(")") {
			return v, p.peek().pos.errorf("expected ) because %s takes no arguments", t.text)
		}
		if op != In && op != NotIn {
			return v, t.pos.errorf("use %s() with IN or NOT IN", t.text)
		}
		v.Kind, v.Text = Sprints, sprintFunction(t.text)+"()"
	case t.kind == word && p.accept("("):
		if t.is("membersOf") {
			return v, t.pos.errorf("use membersOf() in place of the list after IN or NOT IN")
		}
		if !t.is("currentUser") {
			return v, t.pos.errorf("function %s() is not supported yet", t.text)
		}
		if !p.accept(")") {
			return v, p.peek().pos.errorf("expected ) because currentUser takes no arguments")
		}
		if !p.person(field) || op == Is || op == IsNot {
			return v, t.pos.errorf("use currentUser() with =, !=, IN or NOT IN on watcher, assignee or reporter, or a custom people field")
		}
		v.Kind, v.Text = CurrentUser, "currentUser()"
	case t.is("EMPTY") || t.is("NULL"):
		equality := op == Equal || op == NotEqual
		if op != Is && op != IsNot && !(equality && slices.Contains(p.operators(field), Is)) {
			return v, t.pos.errorf("expected a nonempty value for %s %s", field, op)
		}
		v.Kind, v.Text = Empty, "EMPTY"
	case op == Is || op == IsNot:
		return v, t.pos.errorf("expected EMPTY or NULL after %s", op)
	case !t.literal() || strings.ContainsRune(t.text, 0):
		return v, t.pos.errorf("expected a value for %s", field)
	case kind == "float":
		if !decimal.MatchString(t.text) {
			return v, t.pos.errorf("expected a decimal number")
		}
		v.Kind = Number
	case kind == "datepicker" || field == "created" || field == "updated" || field == "duedate":
		if relative.MatchString(t.text) {
			v.Kind = RelativeDate
			break
		}
		layout := "2006-01-02"
		if strings.Contains(t.text, "/") {
			layout = "2006/01/02"
		}
		if strings.Contains(t.text, " ") {
			layout += " 15:04"
		}
		if date, err := time.Parse(layout, t.text); err != nil || date.Format(layout) != t.text {
			return v, t.pos.errorf(`expected a date such as "2026-12-31", "2026/12/31 14:30" or -7d`)
		}
		v.Kind = Date
	case t.kind == word && number.MatchString(t.text):
		v.Kind = Number
	}
	return v, nil
}
