package search

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/jql"
)

var columns = map[jql.Field]string{
	"level": "i.level_id", "project": "i.project_id", "key": "i.id", "type": "i.type_id", "status": "i.status_id",
	"statusCategory": "(SELECT category FROM statuses WHERE id = i.status_id)",
	"resolution":     "(SELECT r.resolution_id FROM issue_resolutions r WHERE r.issue_id = i.id)",
	"priority":       "(-i.priority_id)",
	"assignee":       "i.assignee_account_id", "reporter": "i.reporter_account_id", "labels": "nullif(i.labels, '{}')",
	"watcher": "watcher_ids(i.id, i.project_id)",
	"sprint": `nullif(ARRAY(SELECT i.sprint_id WHERE i.sprint_id IS NOT NULL
		UNION SELECT m.sprint_id FROM sprint_issues m WHERE m.issue_id = i.id ORDER BY 1), '{}')`,
	"created": "i.created_at", "updated": "i.updated_at", "duedate": "i.due_date",
	"summary": "i.summary", "description": "i.description_text", "text": "(i.summary || ' ' || coalesce(i.description_text, ''))",
}

// sprintOrder is the sprint column with the places of the sprints for their IDs.
const sprintOrder = `nullif(ARRAY(SELECT coalesce(s.position, s.id) FROM sprints s
	JOIN (SELECT i.sprint_id AS id UNION SELECT m.sprint_id FROM sprint_issues m WHERE m.issue_id = i.id) x ON x.id = s.id ORDER BY 1), '{}')`

// resolutionOrder is the resolution column with places for IDs.
const resolutionOrder = "(SELECT o.position FROM issue_resolutions r JOIN resolutions o ON o.id = r.resolution_id WHERE r.issue_id = i.id)"

var comparisons = map[jql.Operator]string{
	jql.Equal: "=", jql.NotEqual: "<>", jql.In: "IN", jql.NotIn: "NOT IN",
	jql.Less: "<", jql.LessEqual: "<=", jql.Greater: ">", jql.GreaterEqual: ">=",
}

type builder struct {
	viewer string
	refs   references
	now    time.Time
	args   []any
}

// The issue reader reserves $1 for the viewer.
func (b *builder) bind(value any) string {
	b.args = append(b.args, value)
	return "$" + strconv.Itoa(len(b.args)+1)
}

// Push NOT down to comparisons so a missing custom value still skips a negative.
func (b *builder) expression(e *jql.Expr, negated bool) (string, error) {
	if e == nil {
		return "TRUE", nil
	}
	switch e.Op {
	case jql.And, jql.Or:
		left, err := b.expression(e.Left, negated)
		if err != nil {
			return "", err
		}
		right, err := b.expression(e.Right, negated)
		op := " AND "
		if (e.Op == jql.Or) != negated {
			op = " OR "
		}
		return "(" + left + op + right + ")", err
	case jql.Not:
		return b.expression(e.Right, !negated)
	}
	if f, ok := b.refs.custom[e.Field]; ok {
		return b.custom(e, f, negated)
	}
	test, err := b.builtin(e)
	if negated {
		test = "NOT (" + test + ")"
	}
	return test, err
}

func (b *builder) builtin(e *jql.Expr) (string, error) {
	if e.Field == "attachments" {
		const present = "EXISTS (SELECT 1 FROM attachments a WHERE a.issue_id = i.id AND a.created_at IS NOT NULL)"
		if e.Op == jql.Is {
			return "NOT " + present, nil
		}
		return present, nil
	}
	col := columns[e.Field]
	if e.Values[0].Kind == jql.Empty {
		if e.Op == jql.IsNot || e.Op == jql.NotEqual {
			return col + " IS NOT NULL", nil
		}
		return col + " IS NULL", nil
	}
	if e.Op == jql.Match || e.Op == jql.NotMatch {
		match := wordMatch(col, b.bind(e.Values[0].Text), e.Field == "text")
		if e.Op == jql.NotMatch {
			match = "NOT (" + match + ")"
		}
		return match, nil
	}
	if e.Field == "level" {
		var ids []int64
		for _, v := range e.Values {
			matches := b.refs.levels[v.Text]
			if len(matches) == 0 {
				return "", unknown(e.Field, v)
			}
			ids = append(ids, matches...)
		}
		match := col + " = ANY(" + b.bind(ids) + "::bigint[])"
		if e.Op == jql.NotEqual || e.Op == jql.NotIn {
			match = "NOT (" + match + ")"
		}
		return match, nil
	}
	var values string
	var err error
	if e.Field == "sprint" {
		var ids []int64
		ids, err = b.sprints(e)
		values = b.bind(ids) + "::bigint[]"
	} else {
		values, err = b.params(e)
	}
	if err != nil {
		return "", err
	}
	if e.Field == "labels" || e.Field == "watcher" || e.Field == "sprint" {
		if e.Values[0].Kind == jql.MembersOf {
			values = "ARRAY(" + values + ")"
		} else if e.Field != "sprint" {
			values = "ARRAY[" + values + "]::text[]"
		}
		match := col + " && " + values
		if e.Op == jql.NotEqual || e.Op == jql.NotIn {
			match = "NOT (" + match + ")"
		}
		return match, nil
	}
	test := col + " " + comparisons[e.Op] + " (" + values + ")"
	if e.Values[0].Kind == jql.MembersOf {
		// NULL NOT IN an empty subquery is true. Missing people must still be skipped.
		test = "CASE WHEN " + col + " IS NOT NULL THEN " + test + " END"
	}
	return test, nil
}

func wordMatch(col, param string, indexed bool) string {
	match := "issue_words(" + col + ") @> nullif(issue_words(" + param + "), '{}')"
	if indexed {
		// Prefixes narrow the candidates. Still check whole words.
		match = "(issue_word_prefixes(" + col + ") @> issue_word_prefixes(" + param + ") AND " + match + ")"
	}
	return match
}

func (b *builder) params(e *jql.Expr) (string, error) {
	if v := e.Values[0]; v.Kind == jql.MembersOf {
		id := b.refs.groups[v.Text]
		if id == "" {
			return "", httpapi.Fail(400, fmt.Sprintf("line %d, column %d: unknown group %q", v.Pos.Line, v.Pos.Column, v.Text))
		}
		return "SELECT account_id FROM group_people WHERE group_id = " + b.bind(id) + "::text::uuid", nil
	}
	if e.Values[0].Kind == jql.LinkedIssues {
		return b.linked(e)
	}
	var params []string
	for _, v := range e.Values {
		value, err := b.value(e.Field, v)
		if err != nil {
			return "", err
		}
		param := b.bind(value)
		if b.refs.custom[e.Field].Kind == "float" {
			// The parser checked the decimal syntax and bounded the exponent.
			param += "::text::numeric"
		}
		params = append(params, param)
	}
	return strings.Join(params, ","), nil
}

// Compare each sort column only when all earlier ones tie. NULL comes
// last in either direction, and two NULLs tie.
func (b *builder) page(sorts []jql.Sort, after int64, limit int) string {
	if len(sorts) == 0 {
		sorts = []jql.Sort{{Field: "created", Desc: true}}
	}
	var order []string
	var terms []string
	seen := map[jql.Field]bool{}
	for _, s := range append(sorts, jql.Sort{Field: "key", Desc: true}) {
		if seen[s.Field] {
			continue
		}
		seen[s.Field] = true
		col := b.sortColumn(s.Field)
		direction, op := " ASC", " > "
		if s.Desc {
			direction, op = " DESC", " < "
		}
		order = append(order, col+direction+" NULLS LAST")
		prev := strings.ReplaceAll(col, "i.", "prev.")
		greater := prev + " IS NOT NULL AND (" + col + " IS NULL OR " + col + op + prev + ")"
		if col == "i.id" {
			terms = append(terms, col+op+prev)
			break
		}
		terms = append(terms, greater+" OR "+col+" IS NOT DISTINCT FROM "+prev+" AND (")
	}
	rest := ""
	if after != 0 {
		rest = " AND EXISTS (SELECT 1 FROM issues prev WHERE prev.id = " + b.bind(after) +
			" AND " + access.VisibleIssue("prev", "$1") + " AND (" + strings.Join(terms, " ") + strings.Repeat(")", len(terms)+1)
	}
	return rest + " ORDER BY " + strings.Join(order, ",") + " LIMIT " + b.bind(limit+1)
}
