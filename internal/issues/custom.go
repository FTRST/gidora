package issues

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
)

func (s *Service) formFields(r *http.Request, u auth.User) ([]api.FieldCreateMetadata, error) {
	origin := s.Auth.Origin(r)
	out := fieldInfo(origin, u)
	all, err := fields.List(r.Context(), s.DB, nil)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for _, f := range all {
		if f.Choices() {
			ids = append(ids, f.ID)
		}
	}
	options, err := fields.Options(r.Context(), s.DB, ids)
	if err != nil {
		return nil, err
	}
	for _, f := range all {
		key, schema := f.Key(), f.Schema()
		meta := api.FieldCreateMetadata{Key: &key, FieldId: &key, Name: &f.Name, Schema: &schema, Required: new(bool), HasDefaultValue: new(bool), Operations: &[]string{"set"}}
		if f.Choices() {
			allowed := []any{}
			for _, o := range options[f.ID] {
				if !o.Disabled {
					allowed = append(allowed, choiceValue(origin, o.Id, o.Value))
				}
			}
			meta.AllowedValues = &allowed
		}
		out = append(out, meta)
	}
	return out, nil
}

func choiceValue(origin, id, value string) map[string]string {
	return map[string]string{"id": id, "value": value, "self": origin + "/rest/api/3/customFieldOption/" + id}
}

// A value is one row, including the display text used for history.
type value struct {
	Text     *string         `json:"short_text,omitempty"`
	Amount   *string         `json:"amount,omitempty"`
	Day      *string         `json:"day,omitempty"`
	Moment   *time.Time      `json:"moment,omitempty"`
	Option   *string         `json:"option_id,omitempty"`
	Account  *string         `json:"account_id,omitempty"`
	Document json.RawMessage `json:"document,omitempty"`
	Label    string          `json:"-"`
}

type values map[int64][]value

// moment is empty for a value of another kind.
func (v value) moment() string {
	if v.Moment == nil {
		return ""
	}
	return v.Moment.UTC().Format(TimeFormat)
}

var momentText = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?(Z|[+-]([01]\d|2[0-3]):?[0-5]\d)$`)

// ParseMoment reads a date and time with its offset, and keeps milliseconds.
func ParseMoment(text string) (time.Time, bool) {
	if !momentText.MatchString(text) {
		return time.Time{}, false
	}
	layout := "2006-01-02T15:04:05Z0700"
	if text[len(text)-3] == ':' {
		layout = time.RFC3339
	}
	t, err := time.Parse(layout, text)
	t = t.UTC().Truncate(time.Millisecond)
	return t, err == nil && t.Year() >= 1 && t.Year() <= 9999
}

// MomentHistory returns the exact value and the text that the history keeps.
func MomentHistory(t time.Time) (string, string) {
	return t.UTC().Format(TimeFormat), t.UTC().Format("2006-01-02 15:04:05 UTC")
}

func readValues(ctx context.Context, db metadata.Querier, viewer string, issues, ids []int64) (map[int64]values, error) {
	out := map[int64]values{}
	if len(ids) == 0 || len(issues) == 0 {
		return out, nil
	}
	rows, err := db.Query(ctx, `SELECT v.issue_id, v.field_id, v.short_text, trim_scale(v.amount)::text, to_char(v.day, 'YYYY-MM-DD'), v.moment,
		v.option_id::text, v.account_id, v.document, coalesce(o.value, u.display_name, '')
		FROM custom_values v JOIN issues i ON i.id = v.issue_id
		JOIN custom_fields f ON f.id = v.field_id AND NOT f.trashed
		LEFT JOIN custom_options o ON o.id = v.option_id LEFT JOIN users u ON u.account_id = v.account_id
		WHERE `+access.VisibleIssue("i", "$1")+` AND v.issue_id = ANY($2) AND v.field_id = ANY($3)
		ORDER BY v.issue_id, v.field_id, v.position`, viewer, issues, ids)
	if err != nil {
		return nil, err
	}
	var issueID, fieldID int64
	var v value
	_, err = pgx.ForEachRow(rows, []any{&issueID, &fieldID, &v.Text, &v.Amount, &v.Day, &v.Moment, &v.Option, &v.Account, &v.Document, &v.Label}, func() error {
		if out[issueID] == nil {
			out[issueID] = values{}
		}
		out[issueID][fieldID] = append(out[issueID][fieldID], v)
		return nil
	})
	return out, err
}

func (s *Service) customPage(ctx context.Context, viewer string, found []issue, wanted fieldFilter, people map[string]bool) ([]fields.Field, map[int64]values, error) {
	if !wanted.all && !slices.ContainsFunc(slices.Collect(maps.Keys(wanted.include)), func(k string) bool { return strings.HasPrefix(k, "customfield_") }) {
		return nil, nil, nil
	}
	all := wanted.custom
	if all == nil {
		var err error
		all, err = fields.List(ctx, s.DB, nil)
		if err != nil {
			return nil, nil, err
		}
	}
	all = slices.DeleteFunc(all, func(f fields.Field) bool { return wanted.leave[f.Key()] || !wanted.all && !wanted.include[f.Key()] })
	var ids, issues []int64
	for _, f := range all {
		ids = append(ids, f.ID)
	}
	for _, i := range found {
		issues = append(issues, i.id)
	}
	data, err := readValues(ctx, s.DB, viewer, issues, ids)
	for _, row := range data {
		for _, list := range row {
			for _, v := range list {
				if v.Account != nil {
					people[*v.Account] = true
				}
			}
		}
	}
	return all, data, err
}

func (row values) render(f fields.Field, origin string, person func(string) *api.User) (json.RawMessage, error) {
	var list []any
	for _, v := range row[f.ID] {
		var result any
		switch {
		case v.Text != nil:
			result = *v.Text
		case v.Amount != nil:
			result = json.Number(*v.Amount)
		case v.Day != nil:
			result = *v.Day
		case v.Moment != nil:
			result = v.moment()
		case v.Option != nil:
			result = choiceValue(origin, *v.Option, v.Label)
		case v.Account != nil:
			result = person(*v.Account)
		default:
			result = v.Document
		}
		if !f.Multiple() {
			return json.Marshal(result)
		}
		list = append(list, result)
	}
	return json.Marshal(list)
}

// Decimal normalizes a JSON number without rounding. Only use ParseFloat to check range.
func Decimal(raw string) (string, bool) {
	if raw == "" || !strings.ContainsRune("-0123456789", rune(raw[0])) {
		return "", false
	}
	mantissa, exp, _ := strings.Cut(strings.ToLower(raw), "e")
	digits := strings.Trim(strings.ReplaceAll(strings.TrimPrefix(mantissa, "-"), ".", ""), "0")
	if len(digits) > 15 {
		return "", false
	}
	if len(digits) == 0 {
		return "0", true
	}
	number, err := strconv.ParseFloat(raw, 64)
	if err != nil || number == 0 {
		return "", false
	}
	// Normalize long runs of zeroes before passing the value to PostgreSQL.
	power := 0
	if exp != "" {
		power, err = strconv.Atoi(exp)
		if err != nil {
			return "", false
		}
	}
	sign := ""
	if strings.HasPrefix(mantissa, "-") {
		sign = "-"
		mantissa = mantissa[1:]
	}
	whole, _, _ := strings.Cut(mantissa, ".")
	plain := strings.ReplaceAll(mantissa, ".", "")
	point := len(whole) + power - (len(plain) - len(strings.TrimLeft(plain, "0")))
	if point < -323 || point > 309 {
		return "", false
	}
	switch {
	case point <= 0:
		return sign + "0." + strings.Repeat("0", -point) + digits, true
	case point >= len(digits):
		return sign + digits + strings.Repeat("0", point-len(digits)), true
	default:
		return sign + digits[:point] + "." + digits[point:], true
	}
}

func parseValues(f fields.Field, raw json.RawMessage, options []fields.Option, before []value) ([]value, string) {
	const bad = "Enter a valid value for this field."
	if isNull(raw) {
		return nil, ""
	}
	parts := []json.RawMessage{raw}
	if len(raw) > 0 && raw[0] == '[' {
		if json.Unmarshal(raw, &parts) != nil || len(parts) > 0 && !f.Multiple() {
			return nil, bad
		}
	} else if f.Multiple() {
		return nil, bad
	}
	var out []value
	seen := map[string]bool{}
	for _, part := range parts {
		if isNull(part) {
			return nil, bad
		}
		var v value
		var text string
		switch f.Kind {
		case "textfield":
			if json.Unmarshal(part, &text) != nil || utf8.RuneCountInString(text) > 255 || strings.ContainsRune(text, 0) {
				return nil, "Enter up to 255 characters."
			}
			if text == "" {
				return nil, ""
			}
			v.Text = &text
		case "textarea":
			if msg := CheckDocument(part); msg != "" {
				return nil, msg
			}
			v.Document = part
		case "float":
			n, ok := Decimal(string(part))
			if !ok {
				return nil, "Enter a finite number with at most 15 significant digits."
			}
			v.Amount = &n
		case "datepicker":
			if json.Unmarshal(part, &text) != nil {
				return nil, bad
			}
			if d, err := time.Parse(time.DateOnly, text); err != nil || d.Year() == 0 {
				return nil, "Use a date such as 2027-01-31."
			}
			v.Day = &text
		case "datetime":
			if json.Unmarshal(part, &text) != nil {
				return nil, bad
			}
			moment, ok := ParseMoment(text)
			if !ok {
				return nil, "Use a date and time with its offset from UTC, such as 2027-01-31T09:00:00.000+0100."
			}
			v.Moment = &moment
		case "select", "multiselect":
			var ref struct{ ID, Value *string }
			if json.Unmarshal(part, &ref) != nil {
				return nil, bad
			}
			for _, o := range options {
				if ref.ID != nil && *ref.ID == o.Id || ref.ID == nil && ref.Value != nil && strings.EqualFold(o.Value, *ref.Value) {
					if o.Disabled && !slices.ContainsFunc(before, func(old value) bool { return deref(old.Option) == o.Id }) {
						return nil, bad
					}
					v.Option, v.Label = &o.Id, o.Value
					break
				}
			}
			if v.Option == nil || seen[*v.Option] {
				return nil, bad
			}
			seen[*v.Option] = true
		case "userpicker", "multiuserpicker":
			id, ok := person(part)
			if !ok || id == nil || *id == "" || strings.ContainsRune(*id, 0) || seen[*id] {
				return nil, bad
			}
			seen[*id] = true
			v.Account = id
		default:
			return nil, bad
		}
		out = append(out, v)
	}
	return out, ""
}

func sameValue(a, b value) bool {
	return deref(a.Text) == deref(b.Text) && deref(a.Day) == deref(b.Day) && a.moment() == b.moment() &&
		deref(a.Amount) == deref(b.Amount) && deref(a.Option) == deref(b.Option) &&
		deref(a.Account) == deref(b.Account) && sameJSON(a.Document, b.Document)
}

func historyText(list []value) (string, string) {
	var ids, text []string
	for _, v := range list {
		switch {
		case v.Option != nil:
			ids = append(ids, *v.Option)
			text = append(text, v.Label)
		case v.Account != nil:
			ids = append(ids, *v.Account)
			text = append(text, v.Label)
		case v.Text != nil:
			text = append(text, *v.Text)
		case v.Day != nil:
			text = append(text, *v.Day)
		case v.Moment != nil:
			id, label := MomentHistory(*v.Moment)
			ids, text = append(ids, id), append(text, label)
		case v.Amount != nil:
			text = append(text, *v.Amount)
		}
	}
	return strings.Join(ids, ", "), strings.Join(text, ", ")
}

// customChange is what a save does to custom fields. next has only the fields that
// get a value or lose it.
type customChange struct {
	fields    []fields.Field
	options   map[int64][]fields.Option
	old, next values
}

// readCustom locks and checks the fields in input. It also reads those in also, for
// actions, except any that are gone or in the trash.
func (i issue) readCustom(ctx context.Context, tx pgx.Tx, u auth.User, input map[string]json.RawMessage, also []string) (customChange, error) {
	c := customChange{next: values{}}
	keys := slices.AppendSeq(slices.Clone(also), maps.Keys(input))
	if len(keys) == 0 {
		return c, nil
	}
	errs := map[string]string{}
	for key := range input {
		if strings.ContainsRune(key, 0) {
			return c, httpapi.Invalid(map[string]string{key: "Choose an existing field."})
		}
		errs[key] = "Choose an existing field."
	}
	var err error
	if c.fields, err = fields.List(ctx, tx, keys); err != nil {
		return c, err
	}
	var ids, choices []int64
	for _, f := range c.fields {
		delete(errs, f.Key())
		ids = append(ids, f.ID)
		if f.Choices() {
			choices = append(choices, f.ID)
		}
	}
	if c.options, err = fields.Options(ctx, tx, choices); err != nil {
		return c, err
	}
	data, err := readValues(ctx, tx, u.AccountID, []int64{i.id}, ids)
	if err != nil {
		return c, err
	}
	c.old = data[i.id]
	for _, f := range c.fields {
		raw, given := input[f.Key()]
		if !given {
			continue
		}
		list, msg := parseValues(f, raw, c.options[f.ID], c.old[f.ID])
		if msg == "" {
			var known []value
			if known, err = i.namePeople(ctx, tx, u, list, c.old[f.ID]); err != nil {
				return c, err
			}
			if len(known) < len(list) {
				msg = "Choose an active project member who can edit issues."
			}
			list = known
		}
		for _, v := range list {
			if v.Document == nil {
				continue
			}
			var before json.RawMessage
			if len(c.old[f.ID]) > 0 {
				before = c.old[f.ID][0].Document
			}
			if err := CheckPictures(ctx, tx, u, i.id, f.Key(), v.Document, before); err != nil {
				return c, err
			}
		}
		if msg != "" {
			errs[f.Key()] = msg
		}
		c.next[f.ID] = list
	}
	if len(errs) > 0 {
		return c, httpapi.Invalid(errs)
	}
	return c, nil
}

// namePeople adds the names of people to a list of values. It leaves out those that
// can't be chosen, unless the field already had them.
func (i issue) namePeople(ctx context.Context, tx pgx.Tx, u auth.User, list, old []value) ([]value, error) {
	names := map[string]string{}
	for _, v := range old {
		if v.Account != nil {
			names[*v.Account] = v.Label
		}
	}
	var accounts []string
	for _, v := range list {
		if v.Account != nil {
			accounts = append(accounts, *v.Account)
		}
	}
	if len(accounts) == 0 {
		return list, nil
	}
	rows, err := tx.Query(ctx, `SELECT account_id, display_name FROM users WHERE account_id = ANY($1)
		AND account_id IN (SELECT assignable_users($2, $3))`, accounts, i.projectID, u.AccountID)
	if err != nil {
		return nil, err
	}
	var id, name string
	if _, err = pgx.ForEachRow(rows, []any{&id, &name}, func() error { names[id] = name; return nil }); err != nil {
		return nil, err
	}
	var out []value
	for _, v := range list {
		if label, ok := names[*v.Account]; ok {
			v.Label = label
			out = append(out, v)
		}
	}
	return out, nil
}

func (i issue) saveCustom(ctx context.Context, tx pgx.Tx, u auth.User, c customChange) ([]Change, error) {
	var changes []Change
	for _, f := range c.fields {
		before := c.old[f.ID]
		after, changing := c.next[f.ID]
		if !changing || slices.EqualFunc(before, after, sameValue) {
			continue
		}
		change := Change{Field: f.Name, FieldID: f.Key()}
		change.From, change.FromText = historyText(before)
		change.To, change.ToText = historyText(after)
		changes = append(changes, change)
		_, err := tx.Exec(ctx, `DELETE FROM custom_values v USING issues i WHERE i.id = v.issue_id AND i.id = $1
			AND v.field_id = $2 AND `+access.VisibleIssue("i", "$3"), i.id, f.ID, u.AccountID)
		if err != nil {
			return nil, err
		}
		if len(after) == 0 {
			continue
		}
		_, err = tx.Exec(ctx, `INSERT INTO custom_values(issue_id, field_id, position, short_text, amount, day, moment, option_id, account_id, document)
			SELECT i.id, $2, a.n, a.v->>'short_text', (a.v->>'amount')::numeric, (a.v->>'day')::date, (a.v->>'moment')::timestamptz,
			(a.v->>'option_id')::bigint, a.v->>'account_id', a.v->'document'
			FROM issues i CROSS JOIN jsonb_array_elements($4::jsonb) WITH ORDINALITY AS a(v, n)
			WHERE i.id = $1 AND `+access.VisibleIssue("i", "$3"), i.id, f.ID, u.AccountID, after)
		var pg *pgconn.PgError
		if errors.As(err, &pg) && strings.HasPrefix(pg.Code, "22") {
			return nil, httpapi.Invalid(map[string]string{f.Key(): "Enter a value that can be stored."})
		}
		if err != nil {
			return nil, err
		}
	}
	return changes, nil
}
