package jql

import "strings"

// String prints canonical JQL.
func (q *Query) String() string {
	var b strings.Builder
	if q.Where != nil {
		q.Where.write(&b, 1)
		if len(q.OrderBy) > 0 {
			b.WriteByte(' ')
		}
	}
	for i, s := range q.OrderBy {
		if i == 0 {
			b.WriteString("ORDER BY ")
		} else {
			b.WriteString(", ")
		}
		b.WriteString(string(s.Field))
		if s.Desc {
			b.WriteString(" DESC")
		} else {
			b.WriteString(" ASC")
		}
	}
	return b.String()
}

func (e *Expr) write(b *strings.Builder, min int) {
	level := precedence(e.Op)
	if level < min {
		b.WriteByte('(')
	}
	switch e.Op {
	case And, Or:
		e.Left.write(b, level)
		b.WriteString(" " + string(e.Op) + " ")
		e.Right.write(b, level+1)
	case Not:
		b.WriteString("NOT ")
		e.Right.write(b, level)
	default:
		b.WriteString(string(e.Field) + " " + string(e.Op) + " ")
		list := e.Op == In || e.Op == NotIn
		if e.Values[0].Kind == MembersOf {
			b.WriteString("membersOf")
		} else if e.Values[0].Kind == LinkedIssues {
			b.WriteString("linkedIssues")
		}
		if list {
			b.WriteByte('(')
		}
		for i, v := range e.Values {
			if i > 0 {
				b.WriteString(", ")
			}
			if v.Kind == Versions {
				b.WriteString(v.Text + "(")
				if v.Project != "" {
					b.WriteString(Quote(v.Project))
				}
				b.WriteByte(')')
			} else if v.Kind == Literal || v.Kind == Date || v.Kind == MembersOf || v.Kind == LinkedIssues {
				b.WriteString(Quote(v.Text))
			} else {
				b.WriteString(v.Text)
			}
		}
		if list {
			b.WriteByte(')')
		}
	}
	if level < min {
		b.WriteByte(')')
	}
}
