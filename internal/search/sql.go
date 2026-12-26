package search

import (
	"strconv"
	"strings"
	"time"

	"github.com/occupysaas/gidora/internal/jql"
)

var columns = map[jql.Field]string{
	"project": "i.project_id", "key": "i.id", "type": "i.type_id", "status": "i.status_id",
	"statusCategory": "(SELECT category FROM statuses WHERE id = i.status_id)",
	"resolution":     "(SELECT category FROM statuses WHERE id = i.status_id AND category = 'done')",
	"priority":       "(-i.priority_id)",
	"assignee":       "i.assignee_account_id", "reporter": "i.reporter_account_id", "labels": "nullif(i.labels, '{}')",
	"watcher": "watcher_ids(i.id, i.project_id)",
	"created": "i.created_at", "updated": "i.updated_at", "duedate": "i.due_date",
	"summary": "i.summary", "description": "i.description_text", "text": "(i.summary || ' ' || coalesce(i.description_text, ''))",
}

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

func (b *builder) expression(e *jql.Expr) (string, error) {
	if e == nil {
		return "TRUE", nil
	}
	switch e.Op {
	case jql.And, jql.Or:
		left, err := b.expression(e.Left)
		if err != nil {
			return "", err
		}
		right, err := b.expression(e.Right)
		op := " AND "
		if e.Op == jql.Or {
			op = " OR "
		}
		return "(" + left + op + right + ")", err
	case jql.Not:
		right, err := b.expression(e.Right)
		return "NOT (" + right + ")", err
	}
	col := columns[e.Field]
	if e.Values[0].Kind == jql.Empty {
		if e.Op == jql.IsNot || e.Op == jql.NotEqual {
			return col + " IS NOT NULL", nil
		}
		return col + " IS NULL", nil
	}
	if e.Op == jql.Match || e.Op == jql.NotMatch {
		param := b.bind(e.Values[0].Text)
		words := "issue_words(" + param + ")"
		match := "issue_words(" + col + ") @> nullif(" + words + ", '{}')"
		if e.Field == "text" {
			// The index narrows the candidates. Compare whole words above as well.
			match = "(issue_word_prefixes(" + col + ") @> issue_word_prefixes(" + param + ") AND " + match + ")"
		}
		if e.Op == jql.NotMatch {
			match = "NOT (" + match + ")"
		}
		return match, nil
	}
	var params []string
	for _, v := range e.Values {
		value, err := b.value(e.Field, v)
		if err != nil {
			return "", err
		}
		params = append(params, b.bind(value))
	}
	values := strings.Join(params, ",")
	if e.Field == "labels" || e.Field == "watcher" {
		match := col + " && ARRAY[" + values + "]::text[]"
		if e.Op == jql.NotEqual || e.Op == jql.NotIn {
			match = "NOT (" + match + ")"
		}
		return match, nil
	}
	return col + " " + comparisons[e.Op] + " (" + values + ")", nil
}

// Compare each sort column only when all earlier ones tie. NULL comes
// last in either direction, and two NULLs tie.
func (b *builder) page(sorts []jql.Sort, after int64, limit int) string {
	if len(sorts) == 0 {
		sorts = []jql.Sort{{Field: "created", Desc: true}}
	}
	var order []string
	var terms []string
	seen := map[string]bool{}
	for _, s := range append(sorts, jql.Sort{Field: "key", Desc: true}) {
		col := columns[s.Field]
		if seen[col] {
			continue
		}
		seen[col] = true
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
			" AND prev.project_id IN (SELECT visible_projects($1)) AND (" + strings.Join(terms, " ") + strings.Repeat(")", len(terms)+1)
	}
	return rest + " ORDER BY " + strings.Join(order, ",") + " LIMIT " + b.bind(limit+1)
}
