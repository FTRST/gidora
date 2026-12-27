package issues

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/events"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
)

// Change is one field that a save changed. From and To are IDs, for fields
// that have them. The texts are what people saw at that time.
type Change struct {
	Field    string `json:"field"`
	FieldID  string `json:"fieldId,omitempty"`
	From     string `json:"from,omitempty"`
	FromText string `json:"fromString,omitempty"`
	To       string `json:"to,omitempty"`
	ToText   string `json:"toString,omitempty"`
	// Linked is the ID of another issue that the texts name. Who can't see that
	// issue doesn't get this change, and nobody gets the ID.
	Linked int64 `json:"linked,omitempty"`
}

// Record adds an entry to the issue's history, or nothing if there are no
// changes. Call it in the transaction that makes the changes, with the issue
// locked, so that entries are in the order of their times. Webhooks and rules hear about it.
func Record(ctx context.Context, tx pgx.Tx, issueID int64, author auth.User, changes ...Change) (int64, error) {
	ids, err := RecordAll(ctx, tx, []int64{issueID}, author, changes...)
	if err != nil || len(ids) == 0 {
		return 0, err
	}
	return ids[0], events.Queue(ctx, tx, events.Event{Kind: events.IssueUpdated, Actor: author.AccountID, Issue: issueID, Change: ids[0]})
}

// RecordAll adds the same entry to several issues. It is for one action on many
// issues, about which webhooks and rules don't hear.
func RecordAll(ctx context.Context, tx pgx.Tx, issueIDs []int64, author auth.User, changes ...Change) ([]int64, error) {
	if len(changes) == 0 {
		return nil, nil
	}
	items, err := json.Marshal(changes)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `INSERT INTO issue_changes (issue_id, author_account_id, created_at, items, rule_id)
		SELECT id, $2, clock_timestamp(), $3, nullif($4::bigint, 0) FROM issues WHERE id = ANY($1) AND project_id IN (SELECT visible_projects($2)) RETURNING id`,
		issueIDs, author.AccountID, items, events.Rule(ctx))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// location is the page that lists the issue, or empty if none does. With sprints
// that follows from the sprint and the status, so only changes of those are recorded.
func (i issue) location() string {
	switch {
	case i.hasSprints && i.sprint == nil && i.leftOut:
		return ""
	case i.hasSprints && i.sprint == nil, !i.hasSprints && i.inBacklog:
		return "Backlog"
	}
	return "Board"
}

// edits says whether this is news for the event "Issue edited". The status and the
// assignee have events of their own, and the resolution follows the status. A
// changed link is no news, because not everyone who is told can see its other end.
func (c Change) edits() bool {
	return c.Linked == 0 && !slices.Contains([]string{"status", "resolution", "assignee", "location"}, c.Field)
}

// changesFrom lists the fields that differ from before.
func (i issue) changesFrom(ctx context.Context, tx pgx.Tx, before issue) ([]Change, error) {
	var changes []Change
	add := func(field, from, fromText, to, toText string) {
		if from != to || fromText != toText {
			changes = append(changes, Change{Field: field, From: from, FromText: fromText, To: to, ToText: toText})
		}
	}
	text := func(field, from, to string) { add(field, "", from, "", to) }
	day := func(due *time.Time) string {
		if due == nil {
			return ""
		}
		return due.Format(time.DateOnly)
	}

	add("security", before.level, before.levelName, i.level, i.levelName)
	text("originalEstimate", deref(formatted(before.original)), deref(formatted(i.original)))
	text("remainingEstimate", deref(formatted(before.remaining)), deref(formatted(i.remaining)))
	text("summary", before.summary, i.summary)
	if !sameJSON(before.description, i.description) {
		changes = append(changes, Change{Field: "description"})
	}
	if i.kind.ID != before.kind.ID {
		changes = append(changes, TypeChange(before.kind, i.kind))
	}
	add("status", strconv.Itoa(before.status.ID), before.status.Name, strconv.Itoa(i.status.ID), i.status.Name)
	if i.resolution.ID != before.resolution.ID {
		changes = append(changes, ResolutionChange(before.resolution, i.resolution))
	}
	if !i.hasSprints {
		text("location", before.location(), i.location())
	}
	if i.priority.ID != before.priority.ID || i.priority.Name != before.priority.Name {
		changes = append(changes, PriorityChange(before.priority, i.priority))
	}
	if from, to := deref(before.assignee), deref(i.assignee); from != to {
		names, err := namesOf(ctx, tx, from, to)
		if err != nil {
			return nil, err
		}
		add("assignee", from, names[from], to, names[to])
	}
	// Their order means nothing.
	if !slices.Equal(slices.Sorted(slices.Values(before.labels)), slices.Sorted(slices.Values(i.labels))) {
		text("labels", strings.Join(before.labels, " "), strings.Join(i.labels, " "))
	}
	text("duedate", day(before.due), day(i.due))
	if from, to := before.reporter, i.reporter; from != to {
		names, err := namesOf(ctx, tx, from, to)
		if err != nil {
			return nil, err
		}
		add("reporter", from, names[from], to, names[to])
	}
	return changes, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// sameJSON compares values, because the database writes JSON in its own way.
func sameJSON(a, b json.RawMessage) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}

// namesOf returns people's names by account ID. It uses the transaction,
// because waiting for a second connection while holding one can lock up the pool.
func namesOf(ctx context.Context, tx pgx.Tx, ids ...string) (map[string]string, error) {
	rows, err := tx.Query(ctx, "SELECT account_id, display_name FROM users WHERE account_id = ANY($1)", ids)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	var id, name string
	_, err = pgx.ForEachRow(rows, []any{&id, &name}, func() error {
		names[id] = name
		return nil
	})
	return names, err
}

// visibleChanges omits fields in the trash
// and links to issues that the viewer can't see.
var visibleChanges = ` FROM issue_changes c JOIN issues i ON i.id = c.issue_id
		CROSS JOIN LATERAL (
			SELECT jsonb_agg(item - 'linked' ORDER BY n) AS items
			FROM jsonb_array_elements(c.items) WITH ORDINALITY AS a(item, n)
			WHERE (item->>'fieldId' IS NULL OR EXISTS (
				SELECT 1 FROM custom_fields f WHERE NOT f.trashed AND 'customfield_' || f.id = item->>'fieldId'))
				AND (item->>'linked' IS NULL OR EXISTS (
					SELECT 1 FROM issues o WHERE o.id = (item->>'linked')::bigint AND ` + access.VisibleIssue("o", "$1") + `))
		) shown
		WHERE ` + access.VisibleIssue("i", "$1") + ` AND shown.items IS NOT NULL`
var shownChanges = visibleChanges + " AND c.issue_id = $2"

type changeItem struct {
	Change
	FieldType string `json:"fieldtype"`
}

func changeItems(changes []Change) []changeItem {
	items := make([]changeItem, len(changes))
	for n, c := range changes {
		kind := "custom"
		if c.FieldID == "" {
			c.FieldID = c.Field
			kind = "jira"
		}
		items[n] = changeItem{c, kind}
	}
	return items
}

// ReadChange returns the ID and items of one entry in an issue's history, or nil
// if nothing visible matches the requested fields. With no filter, any field matches.
func ReadChange(ctx context.Context, db metadata.Querier, viewer auth.User, issueID, changeID int64, fieldIDs ...string) (map[string]any, error) {
	rows, err := db.Query(ctx, "SELECT shown.items"+shownChanges+" AND c.id = $3", viewer.AccountID, issueID, changeID)
	if err != nil {
		return nil, err
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[[]Change])
	if err != nil || len(found) == 0 {
		return nil, err
	}
	items := changeItems(found[0])
	if len(fieldIDs) > 0 && !slices.ContainsFunc(items, func(item changeItem) bool { return slices.Contains(fieldIDs, item.FieldID) }) {
		return nil, nil
	}
	return map[string]any{"id": strconv.FormatInt(changeID, 10), "items": items}, nil
}

// RuleMarks returns the marks of what these automation rules did, by rule. Everyone
// learns that it was a rule. Only who administers its project learns which one,
// because its name is written for them.
func RuleMarks(ctx context.Context, db metadata.Querier, viewer auth.User, rules []int64) (map[int64]api.HistoryMetadata, error) {
	kind := "gidora:rule"
	marks := map[int64]api.HistoryMetadata{}
	for _, id := range rules {
		if id != 0 {
			marks[id] = api.HistoryMetadata{Type: &kind}
		}
	}
	if len(marks) == 0 {
		return marks, nil
	}
	rows, err := db.Query(ctx, `SELECT r.id, r.name FROM automation_rules r
		WHERE r.id = ANY($1) AND r.project_id IN (SELECT visible_projects($2)) AND ($3 OR EXISTS (
			SELECT 1 FROM project_permissions g WHERE g.project_id = r.project_id AND g.account_id = $2 AND g.permission = $4))`,
		rules, viewer.AccountID, access.AdministerProjects.Allows(viewer.Administrator, nil), access.AdministerProjects)
	if err != nil {
		return nil, err
	}
	var id int64
	var name string
	_, err = pgx.ForEachRow(rows, []any{&id, &name}, func() error {
		marks[id] = api.HistoryMetadata{Type: &kind, Generator: &api.HistoryMetadataParticipant{Id: new(strconv.FormatInt(id, 10)), Type: &kind, DisplayName: new(name)}}
		return nil
	})
	return marks, err
}

// history answers with the changes to an issue, oldest first.
func (s *Service) history(w http.ResponseWriter, r *http.Request, u auth.User) error {
	startAt, maxResults, err := httpapi.Page(r.URL.Query(), 100, 100)
	if err != nil {
		return err
	}
	i, err := find(r, s.DB, u)
	if err != nil {
		return err
	}
	var total int64
	if err := s.DB.QueryRow(r.Context(), "SELECT count(*)"+shownChanges, u.AccountID, i.id).Scan(&total); err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), historyColumns+shownChanges+" ORDER BY c.id LIMIT $3 OFFSET $4",
		u.AccountID, i.id, maxResults, startAt)
	if err != nil {
		return err
	}
	entries, err := pgx.CollectRows(rows, pgx.RowToStructByPos[historyEntry])
	if err != nil {
		return err
	}
	values, err := s.historyValues(r, u, entries)
	if err != nil {
		return err
	}
	origin := s.Auth.Origin(r)
	self, next, last := httpapi.PageLinks(r, origin, startAt, maxResults, len(values), total)
	page := map[string]any{"self": self, "startAt": startAt, "maxResults": maxResults, "total": total, "isLast": last, "values": values}
	if next != nil {
		page["nextPage"] = next
	}
	httpapi.JSON(w, http.StatusOK, page)
	return nil
}

type historyEntry struct {
	Issue   int64
	ID      int64
	Author  string
	Created time.Time
	Items   []Change
	Rule    int64
}

func (s *Service) historyValues(r *http.Request, u auth.User, entries []historyEntry) ([]map[string]any, error) {
	ids, ruleIDs := make([]string, len(entries)), make([]int64, len(entries))
	for n, e := range entries {
		ids[n], ruleIDs[n] = e.Author, e.Rule
	}
	people, err := s.Auth.Users(r.Context(), ids)
	if err != nil {
		return nil, err
	}
	marks, err := RuleMarks(r.Context(), s.DB, u, ruleIDs)
	if err != nil {
		return nil, err
	}
	origin := s.Auth.Origin(r)
	values := make([]map[string]any, len(entries))
	for n, e := range entries {
		values[n] = map[string]any{
			"id": strconv.FormatInt(e.ID, 10), "author": people[e.Author].API(origin, u),
			"created": e.Created.UTC().Format(TimeFormat), "items": changeItems(e.Items),
		}
		if e.Rule != 0 {
			values[n]["historyMetadata"] = marks[e.Rule]
		}
	}
	return values, nil
}
