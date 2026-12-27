package jira

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/store"
	"github.com/occupysaas/gidora/internal/workflows"
)

type importProject struct {
	*report
	db          *pgx.Conn
	site, admin string
	id          int64
	done        bool
	known       people
	accounts    map[string]string
	mapped      map[string]metadata.Status
	level       int64
	resolutions []metadata.Resolution
}

var (
	taken      = errors.New("the project key is already in use, possibly as a former key")
	changed    = errors.New("the project, workflow, security scheme or administrator changed during import")
	badAddress = errors.New("check the email addresses in Jira and the people CSV")
)

func writeError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	switch err {
	case nil, taken, changed, invalid, badAddress:
		return err
	}
	// Database errors can include the full failing row.
	return errors.New("cannot save the import. Check the database and repeat the command to resume")
}

// Import holds one connection for the site lock. No transaction waits for Jira.
func (c *Client) Import(ctx context.Context, keys []string, path, admin string, db *pgxpool.Pool, out io.Writer) error {
	if err := validateKeys(keys); err != nil {
		return err
	}
	if db == nil {
		return errors.New("set GIDORA_DATABASE_URL to import projects")
	}
	if current, err := store.Current(ctx, db); err != nil || !current {
		return errors.New("cannot confirm a current Gidora schema. Run the matching server first")
	}
	known, info, err := readPeople(path)
	if err != nil {
		return err
	}
	if path != "" && info == nil {
		return errors.New("use an existing -people file from -check")
	}
	for id, p := range known {
		if name, ok := strings.CutPrefix(p.DisplayName, "'"); ok && safeCell(name) == p.DisplayName {
			p.DisplayName = name
			known[id] = p
		}
	}
	var viewer string
	err = db.QueryRow(ctx, `SELECT min(account_id) FROM users WHERE active AND administrator
 AND ($1='' OR email_matches(email, $1)) HAVING count(*)=1`, admin).Scan(&viewer)
	if err != nil {
		return errors.New("choose one active Gidora server administrator with -admin ADDRESS")
	}
	pooled, err := db.Acquire(ctx)
	if err != nil {
		return errors.New("cannot connect to Gidora")
	}
	conn := pooled.Hijack()
	defer conn.Close(context.Background())
	return c.importProjects(ctx, keys, known, viewer, conn, out)
}

func (c *Client) importProjects(ctx context.Context, keys []string, known people, viewer string, conn *pgx.Conn, out io.Writer) error {
	var err error
	site := strings.ToLower(c.site)
	var locked bool
	if err = conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(712404,hashtext($1))", site).Scan(&locked); err != nil || !locked {
		return errors.New("cannot lock this site. Check for another import in progress")
	}
	// Wait for unlock even after cancellation so an immediate retry can start.
	defer conn.Exec(context.Background(), "SELECT pg_advisory_unlock(712404,hashtext($1))", site)
	if _, err = fmt.Fprintf(out, "Import or resume Jira projects %s. Finished projects will be skipped. Default permissions apply on completion.\n", strings.Join(keys, ", ")); err != nil {
		return err
	}
	if c.FileLimit == 0 {
		if _, err := fmt.Fprintln(out, "Files are turned off (GIDORA_ATTACHMENT_MB=0)."); err != nil {
			return err
		}
	}
	me, err := c.identity(ctx)
	if err != nil {
		return err
	}
	known.add(me)
	defs, err := c.definitions(ctx)
	if err != nil {
		return err
	}
	limits, err := readLimits(ctx, conn)
	if err != nil {
		return writeError(ctx, err)
	}
	var jobs []*importProject
	for _, key := range keys {
		r := &report{importing: true, defs: defs, people: people{}, statuses: map[string]Status{}, findings: map[string]*finding{}, limits: limits}
		if err := c.details(ctx, key, r); err != nil {
			return fmt.Errorf("read project %s: %w", key, err)
		}
		for _, person := range r.people {
			known.add(person)
		}
		jobs = append(jobs, &importProject{report: r, db: conn, site: site, admin: viewer, known: known, accounts: map[string]string{}, mapped: map[string]metadata.Status{}})
	}
	var key string
	err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, viewer, "import"); err != nil {
			return err
		}
		if err := workflows.LockChanges(ctx, tx); err != nil {
			return err
		}
		var active bool
		if err := tx.QueryRow(ctx, "SELECT active AND administrator FROM users WHERE account_id=$1 FOR SHARE", viewer).Scan(&active); err != nil || !active {
			return changed
		}
		// Lock resumed projects before the key lock, as project edits do.
		for _, step := range []func(*importProject, context.Context, pgx.Tx) error{(*importProject).lookup, (*importProject).reserve, (*importProject).start} {
			for _, job := range jobs {
				key = job.project.Key
				if err := step(job, ctx, tx); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("start project %s: %w", key, writeError(ctx, err))
	}
	for _, job := range jobs {
		key = job.project.Key
		if job.done {
			if _, err = fmt.Fprintf(out, "%s already imported. Skipping.\n", key); err != nil {
				return err
			}
			continue
		}
		if err := job.readTypes(ctx, conn); err != nil {
			return fmt.Errorf("import %s: %w", key, writeError(ctx, err))
		}
		if err := job.readPages(ctx, c, out); err != nil {
			return fmt.Errorf("import %s: %w. Repeat the command to resume", key, err)
		}
		if err := job.files(ctx, c, out); err != nil {
			return fmt.Errorf("import %s: %w. Repeat the command to resume", key, err)
		}
		if err := c.boards(ctx, key, job.report); err != nil {
			return fmt.Errorf("read boards for %s: %w", key, err)
		}
		if err := job.write(ctx, job.finish); err != nil {
			return fmt.Errorf("finish %s: %w", key, err)
		}
		for id := range job.people {
			job.people[id] = known[id]
		}
		if err := job.print(ctx, key, comparison{}, out); err != nil {
			return err
		}
		if c.reported != nil {
			c.reported(job.report)
		}
	}
	return nil
}
