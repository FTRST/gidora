package metadata

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
)

// Priority is an issue priority. Icon is the number of a drawing in the web app.
type Priority struct {
	Entry
	Colour   string
	Icon     int
	Position int
	Default  bool // for new issues, in the project that it was read for, or the server default
}

// ReadPriorities returns the priorities that viewer may know, in the order people
// see them. Default marks the server default.
func ReadPriorities(ctx context.Context, db Querier, viewer string) ([]Priority, error) {
	rows, err := db.Query(ctx, `SELECT p.id, p.name, p.description, p.colour, p.icon, p.position,
			p.id IS NOT DISTINCT FROM (SELECT default_priority_id FROM priority_schemes WHERE id = 1)
		FROM priorities p
		WHERE p.id IN (SELECT visible_priorities($1)) ORDER BY p.position, p.id`, viewer)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (p Priority, err error) {
		err = row.Scan(&p.ID, &p.Name, &p.Description, &p.Colour, &p.Icon, &p.Position, &p.Default)
		return p, err
	})
}

// ProjectPriorities returns the priorities that projects offer, in the order
// people see them. Without IDs it does so for every project that viewer sees.
func ProjectPriorities(ctx context.Context, db Querier, viewer string, projects ...int64) (map[int64][]Priority, error) {
	rows, err := db.Query(ctx, `SELECT p.id, pr.id, pr.name, pr.description, pr.colour, pr.icon, pr.position,
			pr.id IS NOT DISTINCT FROM s.default_priority_id
		FROM projects p JOIN priority_schemes s ON s.id = p.priority_scheme_id
		JOIN priority_scheme_items i ON i.scheme_id = s.id JOIN priorities pr ON pr.id = i.priority_id
		WHERE p.id IN (SELECT visible_projects($1)) AND (cardinality($2::bigint[]) = 0 OR p.id = ANY($2))
		ORDER BY pr.position, pr.id`,
		viewer, append([]int64{}, projects...))
	if err != nil {
		return nil, err
	}
	all := map[int64][]Priority{}
	var project int64
	var p Priority
	_, err = pgx.ForEachRow(rows, []any{&project, &p.ID, &p.Name, &p.Description, &p.Colour, &p.Icon, &p.Position, &p.Default}, func() error {
		all[project] = append(all[project], p)
		return nil
	})
	return all, err
}

// NewProjectPriorities returns the priorities that a new project offers.
func NewProjectPriorities(ctx context.Context, db Querier) ([]Priority, error) {
	rows, err := db.Query(ctx, `SELECT pr.id, pr.name, pr.description, pr.colour, pr.icon, pr.position,
			pr.id IS NOT DISTINCT FROM s.default_priority_id
		FROM priority_schemes s JOIN priority_scheme_items i ON i.scheme_id = s.id JOIN priorities pr ON pr.id = i.priority_id
		WHERE s.id = 1 ORDER BY pr.position, pr.id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (p Priority, err error) {
		err = row.Scan(&p.ID, &p.Name, &p.Description, &p.Colour, &p.Icon, &p.Position, &p.Default)
		return p, err
	})
}

// LockPriorities keeps the priorities and what projects offer as they are, or for
// a change, keeps everyone else away from them. Take this lock after that of issue
// types, and before that of resolutions.
func LockPriorities(ctx context.Context, tx pgx.Tx, change bool) error {
	lock := "pg_advisory_xact_lock_shared"
	if change {
		lock = "pg_advisory_xact_lock"
	}
	_, err := tx.Exec(ctx, "SELECT "+lock+"(712407)")
	return err
}

// FindPriority returns the priority with this ID, or if id is empty, with this name.
func FindPriority(all []Priority, id, name string) (Priority, bool) {
	for _, p := range all {
		if id != "" && strconv.Itoa(p.ID) == id || id == "" && strings.EqualFold(p.Name, name) {
			return p, true
		}
	}
	return Priority{}, false
}

// FirstPriority returns what a new issue starts with. all must have a priority.
func FirstPriority(all []Priority) Priority {
	for _, p := range all {
		if p.Default {
			return p
		}
	}
	return all[0]
}

// PriorityAPI returns a priority in the API's format.
func PriorityAPI(p Priority, origin string) api.Priority {
	return api.Priority{
		Self: ptr(fmt.Sprintf("%s/rest/api/3/priority/%d", origin, p.ID)), Id: ptr(strconv.Itoa(p.ID)),
		Name: &p.Name, Description: &p.Description, StatusColor: &p.Colour, AvatarId: new(int64(p.Icon)), IsDefault: &p.Default,
	}
}

// PrioritiesAPI returns priorities in the API's format.
func PrioritiesAPI(all []Priority, origin string) []api.Priority {
	out := make([]api.Priority, len(all))
	for n, p := range all {
		out[n] = PriorityAPI(p, origin)
	}
	return out
}
