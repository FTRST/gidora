package search

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/jql"
	"github.com/occupysaas/gidora/internal/worktime"
)

var columns = map[jql.Field]string{
	"level": "i.level_id", "project": "i.project_id", "key": "i.id", "type": "i.type_id", "status": "i.status_id",
	"statusCategory": "(SELECT category FROM statuses WHERE id = i.status_id)",
	"resolution":     "(SELECT r.resolution_id FROM issue_resolutions r WHERE r.issue_id = i.id)",
	"priority":       "(-(SELECT position FROM priorities WHERE id = i.priority_id))",
	"assignee":       "i.assignee_account_id", "reporter": "i.reporter_account_id", "labels": "nullif(i.labels, '{}')",
	"voter":     "nullif(" + access.VoterIDs(true) + ", '{}')",
	"timeSpent": worktime.Spent, "originalEstimate": "i.original_estimate", "remainingEstimate": "i.remaining_estimate",
	"worklogAuthor": "nullif(ARRAY(SELECT w.author_account_id" + worktime.Visible + "), '{}')",
	"votes":         "cardinality(" + access.VoterIDs(false) + ")",
	"watcher":       "watcher_ids(i.id, i.project_id)", // only for sorting
	"created":       "i.created_at", "updated": "i.updated_at", "duedate": "i.due_date",
	"summary": "i.summary", "description": "i.description_text", "text": "(i.summary || ' ' || coalesce(i.description_text, ''))",
}

// sprintOrder is the sprint column with the places of the sprints for their IDs.
const sprintOrder = `nullif(ARRAY(SELECT coalesce(s.position, s.id) FROM sprints s
	JOIN (SELECT i.sprint_id AS id UNION SELECT m.sprint_id FROM sprint_issues m WHERE m.issue_id = i.id) x ON x.id = s.id ORDER BY 1), '{}')`

// resolutionOrder is the resolution column with places for IDs.
const resolutionOrder = "(SELECT o.position FROM issue_resolutions r JOIN resolutions o ON o.id = r.resolution_id WHERE r.issue_id = i.id)"

// These are never NULL. Without NULLS LAST PostgreSQL can read them from an index.
var required = map[jql.Field]bool{"project": true, "key": true, "type": true, "status": true, "priority": true, "reporter": true, "created": true, "updated": true, "summary": true}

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
	switch e.Field {
	case "worklogDate":
		some := "EXISTS (SELECT 1" + worktime.Visible + ")"
		if e.Values[0].Kind == jql.Empty {
			if negative(e, negated) {
				return some, nil
			}
			return "NOT " + some, nil
		}
		params, err := b.params(e)
		if err != nil {
			return "", err
		}
		op := comparisons[e.Op]
		if e.Op == jql.NotEqual {
			op = "="
		}
		if e.Op == jql.NotIn {
			op = "IN"
		}
		test := "EXISTS (SELECT 1" + worktime.Visible + " AND (w.started AT TIME ZONE 'UTC')::date " + op + " (" + params + "))"
		if negative(e, negated) {
			return "(" + some + " AND NOT " + test + ")", nil
		}
		return test, nil
	case "watcher":
		return b.watchers(e, negated)
	case "sprint":
		return b.inSprints(e, negated)
	case "component":
		return b.inComponents(e, negated)
	case "fixVersion", "affectedVersion":
		return b.inVersions(e, negated)
	case "parent":
		return b.parents(e, negated)
	}
	test, err := b.builtin(e, negated)
	if negated {
		test = "NOT (" + test + ")"
	}
	return test, err
}

func (b *builder) builtin(e *jql.Expr, negated bool) (string, error) {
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
		text := e.Values[0].Text
		param := b.bind(text)
		match := wordMatch(col, param, text, e.Field == "text")
		if e.Field != "text" && e.Op == jql.Match && !negated {
			// These are part of the text, so its index finds the candidates.
			// Not for a negative, which must skip an issue without a description.
			match = "(issue_word_prefixes(" + columns["text"] + ") @> issue_word_prefixes(" + param + ") AND " + match + ")"
		}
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
	values, err := b.params(e)
	if err != nil {
		return "", err
	}
	if e.Field == "labels" || e.Field == "worklogAuthor" || e.Field == "voter" {
		array := "ARRAY[" + values + "]::text[]"
		if e.Values[0].Kind == jql.MembersOf {
			array = "ARRAY(" + values + ")"
		}
		match := col + " && " + array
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

// negative says whether e, or its opposite if negated, is about not having
// a value of a field that can have several. Without any value it never fits,
// except for IS EMPTY.
func negative(e *jql.Expr, negated bool) bool {
	return (e.Op == jql.NotEqual || e.Op == jql.NotIn || e.Op == jql.IsNot) != negated
}

// inSprints compares the sprint an issue is in and the closed ones it was in.
func (b *builder) inSprints(e *jql.Expr, negated bool) (string, error) {
	const some = "(i.sprint_id IS NOT NULL OR EXISTS (SELECT 1 FROM sprint_issues m WHERE m.issue_id = i.id))"
	if e.Values[0].Kind == jql.Empty {
		if negative(e, negated) {
			return some, nil
		}
		return "NOT " + some, nil
	}
	ids, err := b.sprints(e)
	if err != nil {
		return "", err
	}
	param := b.bind(ids) + "::bigint[]"
	match := "(i.sprint_id IS NOT NULL AND i.sprint_id = ANY(" + param + ") OR i.id IN (SELECT m.issue_id FROM sprint_issues m WHERE m.sprint_id = ANY(" + param + ")))"
	if negative(e, negated) {
		match = "(" + some + " AND NOT " + match + ")"
	}
	return match, nil
}

// inComponents compares the components of an issue, of which it can have several.
func (b *builder) inComponents(e *jql.Expr, negated bool) (string, error) {
	return b.inList(e, negated, "FROM issue_components l WHERE TRUE", "l.component_id", func(v jql.Value) ([]int64, bool) {
		found := b.refs.components[v.Text]
		return found, len(found) > 0
	})
}

// inVersions compares the versions that fix an issue, or those that affect it.
func (b *builder) inVersions(e *jql.Expr, negated bool) (string, error) {
	rows := "FROM issue_versions l WHERE l.fixes"
	if e.Field == "affectedVersion" {
		rows = "FROM issue_versions l WHERE NOT l.fixes"
	}
	return b.inList(e, negated, rows, "l.version_id", func(v jql.Value) ([]int64, bool) {
		if v.Kind == jql.Versions {
			// A project can have no such version.
			return b.refs.versionCalls[versionCall{v.Text, v.Project}], v.Project == "" || b.refs.projects[v.Project] != ""
		}
		found := b.refs.versions[v.Text]
		return found, len(found) > 0
	})
}

// inList compares what an issue has in rows, which are about l and end in a condition.
// ids returns what a value stands for, or false if it's unknown.
func (b *builder) inList(e *jql.Expr, negated bool, rows, column string, ids func(jql.Value) ([]int64, bool)) (string, error) {
	some := "EXISTS (SELECT 1 " + rows + " AND l.issue_id = i.id)"
	if e.Values[0].Kind == jql.Empty {
		if negative(e, negated) {
			return some, nil
		}
		return "NOT " + some, nil
	}
	all := []int64{}
	for _, v := range e.Values {
		found, known := ids(v)
		if !known {
			return "", unknown(e.Field, v)
		}
		all = append(all, found...)
	}
	match := "i.id IN (SELECT l.issue_id " + rows + " AND " + column + " = ANY(" + b.bind(all) + "::bigint[]))"
	if negative(e, negated) {
		match = "(" + some + " AND NOT " + match + ")"
	}
	return match, nil
}

// parents compares the parent. One that the viewer can't see is as good as none, so
// no comparison tells of it, not even a negative.
func (b *builder) parents(e *jql.Expr, negated bool) (string, error) {
	seen := "i.parent_id IN (SELECT parent.id FROM issues parent WHERE " + access.VisibleIssue("parent", "$1") + ")"
	if e.Values[0].Kind == jql.Empty {
		if negative(e, negated) {
			return seen, nil
		}
		return "(i.parent_id IS NULL OR NOT " + seen + ")", nil
	}
	// Whoever names one can see it.
	ids, err := b.params(e)
	if err != nil {
		return "", err
	}
	if negative(e, negated) {
		return "(" + seen + " AND i.parent_id NOT IN (" + ids + "))", nil
	}
	return "i.parent_id IN (" + ids + ")", nil
}

// watchers compares the active people who watch an issue and can see it. Like
// an empty field, an issue without any fits no comparison, not even a negative.
// Whom to look at is decided once for all issues, not for each of them.
func (b *builder) watchers(e *jql.Expr, negated bool) (string, error) {
	watched := func(people string) string {
		only := ""
		if people != "" {
			only = " AND w.account_id " + people
		}
		return "i.id IN (SELECT w.issue_id FROM issue_watchers w JOIN users u USING (account_id) JOIN issues x ON x.id = w.issue_id" +
			" WHERE w.watching AND u.active" + only + " AND " + access.SeesIssue("x", "u", people) + ")"
	}
	if e.Values[0].Kind == jql.Empty {
		if negative(e, negated) {
			return watched(""), nil
		}
		return "NOT " + watched(""), nil
	}
	people, err := b.params(e)
	if err != nil {
		return "", err
	}
	if e.Values[0].Kind == jql.MembersOf {
		people = "IN (" + people + ")"
	} else {
		people = "= ANY(ARRAY[" + people + "]::text[])"
	}
	if negative(e, negated) {
		return "(" + watched("") + " AND NOT " + watched(people) + ")", nil
	}
	return watched(people), nil
}

// shortText is so short that no word in it reaches the length of a prefix, even
// if lower case makes it longer.
const shortText = 40

func wordMatch(col, param, text string, indexed bool) string {
	if !indexed {
		return "issue_words(" + col + ") @> nullif(issue_words(" + param + "), '{}')"
	}
	// PostgreSQL doesn't know what a SELECT will return and takes the word for a
	// rare one. That is on purpose. For a word in nearly every text it would skip
	// the index and split them all again, which takes far longer.
	prefixes := "issue_word_prefixes(" + col + ") @> (SELECT nullif(issue_word_prefixes(" + param + "), '{}'))"
	if utf8.RuneCountInString(text) <= shortText {
		// A word equals a prefix that was not cut off.
		return prefixes
	}
	// Prefixes narrow the candidates. Still check whole words.
	return "(" + prefixes + " AND " + wordMatch(col, param, text, false) + ")"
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
		if b.refs.custom[e.Field].Kind == "float" || e.Field == "votes" {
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
		if !required[s.Field] {
			direction += " NULLS LAST"
		}
		order = append(order, col+direction)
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
