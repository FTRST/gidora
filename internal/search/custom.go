package search

import (
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/jql"
)

var customColumns = map[string]string{
	"textfield": "v.short_text", "textarea": "issue_plain_text(v.document)",
	"float": "v.amount", "datepicker": "v.day", "datetime": "v.moment",
	"select": "v.option_id", "multiselect": "v.option_id",
	"userpicker": "v.account_id", "multiuserpicker": "v.account_id",
}

func (b *builder) custom(e *jql.Expr, f fields.Field, negated bool) (string, error) {
	col := customColumns[f.Kind]
	field := "v.field_id = " + b.bind(f.ID)
	if e.Op == jql.Match && !negated {
		// Written like this, only the index of words fits. With the one of the
		// field, PostgreSQL would split each text into words again.
		field = "(" + field + ") IS TRUE"
	}
	from := "SELECT 1 FROM custom_values v WHERE v.issue_id = i.id AND " + field + " AND " + fields.Exists("v.field_id", "i")
	if f.Kind == "textarea" && e.Op == jql.Match && !negated {
		from += " AND v.document IS NOT NULL" // A text with the words isn't empty.
	} else if f.Kind == "textarea" {
		from += " AND v.document IS NOT NULL AND btrim(" + col + ") <> ''"
	} else {
		from += " AND " + col + " IS NOT NULL"
	}
	present := "EXISTS (" + from + ")"
	if e.Values[0].Kind == jql.Empty {
		if (e.Op == jql.Is || e.Op == jql.Equal) != negated {
			return "NOT " + present, nil
		}
		return present, nil
	}
	op := e.Op
	switch op {
	case jql.NotEqual:
		op = jql.Equal
		negated = !negated
	case jql.NotIn:
		op = jql.In
		negated = !negated
	case jql.NotMatch:
		op = jql.Match
		negated = !negated
	}
	var test string
	if op == jql.Match {
		test = wordMatch(col, b.bind(e.Values[0].Text), e.Values[0].Text, true)
	} else if f.Choices() {
		ids := []int64{}
		for _, v := range e.Values {
			found := b.refs.options[choice{f.ID, v.Text}]
			if len(found) == 0 {
				return "", unknown(e.Field, v)
			}
			ids = append(ids, found...)
		}
		test = col + " = ANY(" + b.bind(ids) + "::bigint[])"
	} else {
		values, err := b.params(e)
		if err != nil {
			return "", err
		}
		test = col + " " + comparisons[op] + " (" + values + ")"
	}
	if negated {
		if f.Multiple() {
			// A different entry on the same issue must not satisfy a negative.
			return "(" + present + " AND NOT EXISTS (" + from + " AND " + test + "))", nil
		}
		test = "NOT (" + test + ")"
	}
	return "EXISTS (" + from + " AND " + test + ")", nil
}

func (b *builder) sortColumn(field jql.Field) string {
	f, ok := b.refs.custom[field]
	if !ok {
		switch field {
		case "sprint":
			return sprintOrder
		case "resolution":
			return resolutionOrder
		case "priority":
			return "(SELECT position FROM priorities WHERE id = i.priority_id)"
		}
		return columns[field]
	}
	col, join := customColumns[f.Kind], ""
	if f.Choices() {
		col, join = "o.position", " JOIN custom_options o ON o.id = v.option_id"
	}
	return "(SELECT " + col + " FROM custom_values v" + join + " WHERE v.issue_id = i.id AND v.field_id = " + b.bind(f.ID) + " AND v.position = 1 AND " + fields.Exists("v.field_id", "i") + ")"
}
