package jira

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/store"
)

type comparison struct {
	db         *pgxpool.Pool
	admin      string
	statuses   []metadata.Status
	limits     limits
	types      []metadata.Type
	priorities []metadata.Priority
}

// builtIn stands for the types of a server that isn't there yet.
var builtIn = []metadata.Type{{Entry: metadata.Entry{Name: "Task"}}, {Entry: metadata.Entry{Name: "Bug"}}, {Entry: metadata.Entry{Name: "Story"}},
	{Entry: metadata.Entry{Name: "Epic"}, Level: metadata.EpicLevel}, {Entry: metadata.Entry{Name: "Sub-task"}, Level: metadata.SubtaskLevel}}

// builtInPriorities stands for the priorities of a server that isn't there yet.
var builtInPriorities = []metadata.Priority{
	{Entry: metadata.Entry{ID: 1, Name: "Highest"}, Position: 1},
	{Entry: metadata.Entry{ID: 2, Name: "High"}, Position: 2},
	{Entry: metadata.Entry{ID: 3, Name: "Medium"}, Position: 3, Default: true},
	{Entry: metadata.Entry{ID: 4, Name: "Low"}, Position: 4},
	{Entry: metadata.Entry{ID: 5, Name: "Lowest"}, Position: 5},
}

func readLimits(ctx context.Context, db metadata.Querier) (limits, error) {
	rows, err := db.Query(ctx, "SELECT 'role/' || lower(name), id::text FROM roles UNION ALL SELECT 'group/' || lower(name), id::text FROM groups")
	if err != nil {
		return nil, err
	}
	all := limits{}
	var name, id string
	_, err = pgx.ForEachRow(rows, []any{&name, &id}, func() error { all[name] = id; return nil })
	return all, err
}

func compare(ctx context.Context, db *pgxpool.Pool) (comparison, error) {
	d := comparison{db: db, types: builtIn, priorities: builtInPriorities}
	if db == nil {
		return d, nil
	}
	current, err := store.Current(ctx, db)
	if err != nil || !current {
		return d, errors.New("cannot confirm a current Gidora schema. Check the database connection and run the matching server first")
	}
	err = db.QueryRow(ctx, "SELECT coalesce(min(account_id),'') FROM users WHERE administrator AND active").Scan(&d.admin)
	if err != nil {
		return d, errors.New("cannot read Gidora administrators")
	}
	d.statuses, err = metadata.ReadStatuses(ctx, db)
	if err != nil {
		return d, errors.New("cannot read Gidora statuses")
	}
	d.limits, err = readLimits(ctx, db)
	if err != nil {
		return d, errors.New("cannot read Gidora roles and groups")
	}
	d.types, err = metadata.NewProjectTypes(ctx, db)
	if err != nil {
		return d, errors.New("cannot read Gidora issue types")
	}
	d.priorities, err = metadata.NewProjectPriorities(ctx, db)
	if err != nil {
		return d, errors.New("cannot read Gidora priorities")
	}
	return d, nil
}

// KeyTaken includes former keys of projects visible to viewer.
func KeyTaken(ctx context.Context, db *pgxpool.Pool, viewer, key string) (bool, error) {
	var taken bool
	err := db.QueryRow(ctx, "SELECT EXISTS (SELECT FROM visible_projects($1) AS p(id) WHERE id=project_with_key($2))", viewer, key).Scan(&taken)
	if err != nil {
		return false, errors.New("cannot check Gidora project keys")
	}
	return taken, nil
}

func (d comparison) account(ctx context.Context, email string) (bool, error) {
	var found bool
	err := d.db.QueryRow(ctx, "SELECT EXISTS (SELECT FROM users WHERE email_matches(email, $1))", email).Scan(&found)
	if err != nil {
		return false, errors.New("cannot check Gidora accounts")
	}
	return found, nil
}

func (r *report) compare(ctx context.Context, key string, d comparison) error {
	if d.db != nil {
		if d.admin == "" {
			r.notes = append(r.notes, "No active Gidora administrator. Key availability is unknown.")
		} else {
			taken, err := KeyTaken(ctx, d.db, d.admin, key)
			if err != nil {
				return err
			}
			if taken {
				r.notes = append(r.notes, "Gidora project key is taken. Import would stop.")
			} else {
				r.notes = append(r.notes, "Gidora project key is free.")
			}
		}
		for _, id := range slices.Sorted(maps.Keys(r.statuses)) {
			s := r.statuses[id]
			for _, local := range d.statuses {
				if strings.EqualFold(local.Name, s.Name) && local.Category != category(s) {
					r.notes = append(r.notes, note{"category", []string{local.Name}})
				}
			}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(r.people)) {
		p := r.people[id]
		if p.Active != nil && !*p.Active {
			r.add(changes, "Inactive people in Jira", 1, "")
		}
		if p.EmailAddress == "" {
			r.add(changes, "People without an email address", 1, "")
			continue
		}
		if d.db != nil {
			found, err := d.account(ctx, p.EmailAddress)
			if err != nil {
				return err
			}
			if found {
				r.notes = append(r.notes, note{"existing", []string{id}})
			}
		}
	}
	return nil
}
