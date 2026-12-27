// Package reports works out what issues were like in the past. All reports use
// it. See docs/designs/r1-report-history.md.
package reports

import (
	"context"
	"errors"
	"math/big"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/search"
)

// State is what an issue was like just before a moment. So at the moment when a
// sprint was completed, it still has all its issues.
type State struct {
	// Exists is false before the issue was created. Then the rest is empty.
	Exists bool
	Status Status
	// Sprint is 0 for none, and for a sprint that was deleted since. A sub-task has none,
	// because it is planned with its parent and its history doesn't name sprints.
	Sprint int64
	// Estimate is nil for none. It is shared, so don't change it.
	Estimate *big.Rat
	// Unsure says what is only a guess, for an issue that came with an import.
	Unsure struct{ Status, Sprint, Estimate bool }
}

// Status has the name of today, or the last known one if it was deleted. ID is 0 and
// Category is empty if nobody knows them.
type Status struct {
	ID       int
	Name     string
	Category metadata.Category // at that time
}

// TimedOut is the answer to a report that takes too long.
var TimedOut = httpapi.Fail(503, "The report timed out.")

var notInOrder = errors.New("the moments of a report must be in order")

// Read calls each for the issues of a project that viewer can see now, with one state for
// each moment, in the order of the issues' IDs. sprints limits it to issues that were ever
// in one of them, without sub-tasks. None means all issues. moments must be in order. Neither keep states nor use
// the database in each. The caller checks that viewer can see the project.
func Read(ctx context.Context, db *pgxpool.Pool, viewer auth.User, project int64, sprints []int64, moments []time.Time, each func(issue int64, states []State) error) error {
	if !slices.IsSortedFunc(moments, time.Time.Compare) {
		return notInOrder
	}
	return InTime(ctx, db, func(tx pgx.Tx) error {
		p, err := readProject(ctx, tx, viewer, project)
		if err != nil {
			return err
		}
		// Issues that a closed sprint finished leave it without an entry in their history, and
		// imported ones have none at all. sprint_issues knows both.
		return p.issues(ctx, tx, viewer, ` AND i.project_id = $3
			AND (cardinality($4::bigint[]) = 0 OR NOT `+issues.Follows("i")+` AND (i.sprint_id = ANY($4) OR EXISTS (SELECT 1 FROM sprint_issues m WHERE m.issue_id = i.id AND m.sprint_id = ANY($4))
				OR EXISTS (SELECT 1 FROM issue_changes c WHERE c.issue_id = i.id
					AND c.items @> '[{"field": "sprint"}]' AND jsonb_path_exists(c.items, `+ofSprints+`, jsonb_build_object('sprints', $4::text[])))))`,
			[]any{project, append([]int64{}, sprints...)}, moments, each)
	})
}

// ReadFilter is Read for the issues of all projects that viewer finds with a query now. Only
// their statuses are known. It returns search.BadFilter if the query can't run for viewer.
func ReadFilter(ctx context.Context, db *pgxpool.Pool, viewer auth.User, query string, moments []time.Time, each func(issue int64, states []State) error) error {
	if !slices.IsSortedFunc(moments, time.Time.Compare) {
		return notInOrder
	}
	return search.FilteredAs(ctx, db, viewer, query, func(tx metadata.Querier, filter *search.Filter) error {
		p := past{}
		if err := p.readStatuses(ctx, tx); err != nil {
			return err
		}
		where, args, err := filter.After(1)
		if err != nil {
			return err
		}
		return p.issues(ctx, tx, viewer, where, args, moments, each)
	})
}

// Now returns the time by the clock that writes the history.
func Now(ctx context.Context, db *pgxpool.Pool) (now time.Time, err error) {
	err = db.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now)
	return now, err
}

// InTime runs fn in a transaction that only reads one snapshot, with a limit for each query.
func InTime(ctx context.Context, db *pgxpool.Pool, fn func(pgx.Tx) error) error {
	err := pgx.BeginTxFunc(ctx, db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL statement_timeout = '5s'"); err != nil {
			return err
		}
		return fn(tx)
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "57014" {
		return TimedOut
	}
	return err
}

// past is what all issues of a report have in common.
type past struct {
	estimate *int64 // today's field for estimates
	sprints  []int64
	names    map[int]string // of statuses that still exist
	// categories of each status, the newest first.
	categories map[int][]category
}

type category struct {
	since time.Time // zero for always
	name  metadata.Category
}

func readProject(ctx context.Context, tx pgx.Tx, viewer auth.User, project int64) (past, error) {
	p := past{}
	err := tx.QueryRow(ctx, `SELECT
			(SELECT f.id FROM custom_fields f WHERE f.id = p.estimate_field_id AND NOT f.trashed),
			ARRAY(SELECT s.id FROM sprints s WHERE s.project_id = p.id)
		FROM projects p WHERE p.id = $1 AND p.id IN (SELECT visible_projects($2))`, project, viewer.AccountID).Scan(&p.estimate, &p.sprints)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, nil // it has no issues that they can see either
	}
	if err != nil {
		return p, err
	}
	return p, p.readStatuses(ctx, tx)
}

func (p *past) readStatuses(ctx context.Context, db metadata.Querier) error {
	p.names, p.categories = map[int]string{}, map[int][]category{}
	rows, err := db.Query(ctx, `SELECT c.status_id, nullif(c.since, '-infinity'), c.category::text, s.name
		FROM status_categories c LEFT JOIN statuses s ON s.id = c.status_id ORDER BY c.since DESC`)
	if err != nil {
		return err
	}
	var id int
	var since *time.Time
	var c metadata.Category
	var name *string
	_, err = pgx.ForEachRow(rows, []any{&id, &since, &c, &name}, func() error {
		if since == nil {
			since = &time.Time{}
		}
		p.categories[id] = append(p.categories[id], category{*since, c})
		if name != nil {
			p.names[id] = *name
		}
		return nil
	})
	return err
}

// Changes of the status, the sprint and the field with the estimate. Custom fields can have
// the names of the others, so those must not have a fieldId.
const wanted = `'$[*] ? ((@.field == "status" || @.field == "sprint") && !exists(@.fieldId) || @.fieldId == $estimate)'`

// Changes of the sprint from or to one of $sprints.
const ofSprints = `'$[*] ? (@.field == "sprint" && !exists(@.fieldId) && (@.from == $sprints[*] || @.to == $sprints[*]))'`

// change is one row: an issue as it is now, and one of its changes or none.
type change struct {
	Issue    int64
	Created  time.Time
	Imported *time.Time // when its import from Jira ended, if it came with one
	Status   int
	Sprint   int64
	Follows  bool // a sub-task with a parent
	Estimate *string
	Archived *time.Time

	At       *time.Time
	Field    *string
	ID, Text *string // the value before
}

// issues calls each for the issues i that fit where, which continues the WHERE clause. Its
// arguments start at $3.
func (p past) issues(ctx context.Context, tx metadata.Querier, viewer auth.User, where string, args []any, moments []time.Time, each func(int64, []State) error) error {
	// sprint_issues also repeats what the history says about unfinished issues, which does no harm.
	// The trash forgets when an import ended. It began when the project was created.
	rows, err := tx.Query(ctx, `WITH seen AS MATERIALIZED (
			SELECT i.id, i.created_at, i.status_id, i.sprint_id, v.amount, `+issues.Follows("i")+` AS follows,
				CASE WHEN EXISTS (SELECT 1 FROM jira_originals o WHERE o.issue_id = i.id) THEN (SELECT coalesce(j.finished_at, p.created_at)
					FROM projects p LEFT JOIN jira_imports j ON j.project_id = p.id WHERE p.id = i.project_id) END AS imported,
				`+fields.Exists("$2::bigint", "i")+` AS estimated, i.archived_at
			FROM issues i LEFT JOIN custom_values v ON v.issue_id = i.id AND v.field_id = $2
			WHERE `+access.VisibleIssue("i", "$1")+where+`
		), changes AS (
			SELECT c.issue_id, c.created_at AS at, c.id, a.n, a.item FROM seen JOIN issue_changes c ON c.issue_id = seen.id
			CROSS JOIN LATERAL jsonb_path_query(c.items, `+wanted+`, jsonb_build_object('estimate', 'customfield_' || $2::bigint)) WITH ORDINALITY AS a(item, n)
			UNION ALL
			SELECT m.issue_id, s.completed_at, 0, 0, jsonb_build_object('field', 'sprint', 'from', s.id::text)
			FROM seen JOIN sprint_issues m ON m.issue_id = seen.id JOIN sprints s ON s.id = m.sprint_id WHERE s.completed_at IS NOT NULL)
		SELECT i.id, i.created_at, i.imported, i.status_id, coalesce(i.sprint_id, 0), i.follows, CASE WHEN i.estimated THEN i.amount::text END, i.archived_at,
			c.at, CASE WHEN c.item ? 'fieldId' THEN CASE WHEN i.estimated THEN 'estimate' ELSE '' END ELSE c.item->>'field' END,
			c.item->>'from', c.item->>'fromString'
		FROM seen i LEFT JOIN changes c ON c.issue_id = i.id ORDER BY i.id, c.at DESC, c.id DESC, c.n DESC`,
		// Not a prepared statement. PostgreSQL would soon use one plan for projects of every size.
		append([]any{pgx.QueryExecModeDescribeExec, viewer.AccountID, p.estimate}, args...)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	states := make([]State, len(moments))
	var history []change // of one issue
	finish := func() error {
		if len(history) == 0 {
			return nil
		}
		p.follow(history, moments, states)
		id := history[0].Issue
		history = history[:0]
		return each(id, states)
	}
	for rows.Next() {
		var c change
		if err := rows.Scan(&c.Issue, &c.Created, &c.Imported, &c.Status, &c.Sprint, &c.Follows, &c.Estimate, &c.Archived, &c.At, &c.Field, &c.ID, &c.Text); err != nil {
			return err
		}
		if len(history) > 0 && history[0].Issue != c.Issue {
			if err := finish(); err != nil {
				return err
			}
		}
		history = append(history, c)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return finish()
}

// follow fills in the states of one issue. It starts with what the issue is like now and
// undoes its changes, the newest first.
func (p past) follow(history []change, moments []time.Time, states []State) {
	now := history[0]
	s := State{Exists: true, Status: Status{ID: now.Status, Name: p.names[now.Status]}, Sprint: now.Sprint}
	s.Estimate, _ = number(now.Estimate)
	known := map[string]bool{} // what the import brought a history of
	if now.Imported != nil {
		for _, c := range history {
			if c.At != nil && !c.At.After(*now.Imported) {
				known[*c.Field] = true
			}
		}
	}
	readable := true
	next := 0
	for n := len(moments) - 1; n >= 0; n-- {
		moment := moments[n]
		if !now.Created.Before(moment) || now.Archived != nil && now.Archived.Before(moment) {
			states[n] = State{}
			continue
		}
		for ; next < len(history) && history[next].At != nil && !history[next].At.Before(moment); next++ {
			c := history[next]
			switch *c.Field {
			case "status":
				s.Status = p.status(c)
			case "sprint":
				s.Sprint = p.sprint(c)
			case "estimate":
				s.Estimate, readable = number(c.Text)
			}
		}
		s.Status.Category = p.category(s.Status.ID, moment)
		before := now.Imported != nil && !moment.After(*now.Imported)
		if now.Follows {
			s.Sprint = 0
		}
		s.Unsure.Status = before && !known["status"]
		s.Unsure.Sprint = before && !now.Follows // an import has no history of sprints
		s.Unsure.Estimate = !readable || before && !known["estimate"]
		states[n] = s
	}
}

func (p past) status(c change) Status {
	s := Status{Name: value(c.Text)}
	s.ID, _ = strconv.Atoi(value(c.ID))
	if name, exists := p.names[s.ID]; exists {
		s.Name = name
	}
	return s
}

func (p past) sprint(c change) int64 {
	id, _ := strconv.ParseInt(value(c.ID), 10, 64)
	if !slices.Contains(p.sprints, id) {
		return 0
	}
	return id
}

func (p past) category(status int, moment time.Time) metadata.Category {
	for _, c := range p.categories[status] {
		if c.since.Before(moment) {
			return c.name
		}
	}
	return ""
}

// number reads an estimate. It returns false for text that isn't a number, which
// only an import can bring.
func number(text *string) (*big.Rat, bool) {
	if value(text) == "" {
		return nil, true
	}
	plain, ok := issues.Decimal(*text)
	if !ok {
		return nil, false
	}
	return new(big.Rat).SetString(plain)
}

func value(text *string) string {
	if text == nil {
		return ""
	}
	return *text
}
