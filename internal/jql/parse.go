package jql

import (
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	maxDepth  = 50
	maxValues = 1000
)

type parser struct {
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
	tokens, err := lex(input)
	if err != nil {
		return nil, err
	}
	p := parser{tokens}
	q := &Query{}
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
	if list && !p.accept("(") {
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
		if !list || !p.accept(",") {
			break
		}
	}
	if list && !p.accept(")") {
		return nil, p.peek().pos.errorf("expected a comma or ) after the value")
	}
	return e, nil
}

var fields = map[string]Field{
	"project": "project", "key": "key", "issuekey": "key", "issue": "key", "id": "key",
	"summary": "summary", "description": "description", "text": "text",
	"type": "type", "issuetype": "type", "status": "status", "statuscategory": "statusCategory",
	"priority": "priority", "resolution": "resolution", "assignee": "assignee", "reporter": "reporter", "watcher": "watcher",
	"labels": "labels", "created": "created", "createddate": "created",
	"updated": "updated", "updateddate": "updated", "duedate": "duedate", "due": "duedate",
}

func (p *parser) field() (Field, error) {
	t := p.take()
	if t.kind != word && t.kind != quoted {
		return "", t.pos.errorf("expected a field name")
	}
	name := strings.ToLower(t.text)
	if strings.HasPrefix(name, "cf[") {
		return "", t.pos.errorf("custom fields are not supported yet")
	}
	if t.kind == word && p.peek().is("(") {
		return "", t.pos.errorf("function %s() is not supported as a field", t.text)
	}
	field, ok := fields[name]
	if !ok {
		return "", t.pos.errorf("unknown field %q", t.text)
	}
	return field, nil
}

func operators(field Field) []Operator {
	switch field {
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
	case "priority", "resolution", "assignee", "reporter", "watcher", "labels", "duedate":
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
	allowed := operators(field)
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

func (p *parser) value(field Field, op Operator) (Value, error) {
	t := p.take()
	v := Value{Pos: t.pos, Text: t.text}
	switch {
	case t.kind == word && p.accept("("):
		if !t.is("currentUser") {
			return v, t.pos.errorf("function %s() is not supported yet", t.text)
		}
		if !p.accept(")") {
			return v, p.peek().pos.errorf("expected ) because currentUser takes no arguments")
		}
		if field != "assignee" && field != "reporter" && field != "watcher" || op == Is || op == IsNot {
			return v, t.pos.errorf("use currentUser() with =, !=, IN or NOT IN on watcher, assignee or reporter")
		}
		v.Kind, v.Text = CurrentUser, "currentUser()"
	case t.is("EMPTY") || t.is("NULL"):
		equality := op == Equal || op == NotEqual
		if op != Is && op != IsNot && !(equality && slices.Contains(operators(field), Is)) {
			return v, t.pos.errorf("expected a nonempty value for %s %s", field, op)
		}
		v.Kind, v.Text = Empty, "EMPTY"
	case op == Is || op == IsNot:
		return v, t.pos.errorf("expected EMPTY or NULL after %s", op)
	case !t.literal():
		return v, t.pos.errorf("expected a value for %s", field)
	case field == "created" || field == "updated" || field == "duedate":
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
