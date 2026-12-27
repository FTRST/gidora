package main

import (
	"context"
	"fmt"
	"os"
	"slices"
	"text/tabwriter"
	"time"

	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/reports"
	"github.com/occupysaas/gidora/internal/store"
)

// measureReports prints how long it takes to work out what issues were like in the
// past. It asks the database, because no operation does only that. It has no limits.
func measureReports(ctx context.Context, times int) error {
	db, err := store.Open(ctx, os.Getenv("GIDORA_DATABASE_URL"))
	if err != nil {
		return err
	}
	defer db.Close()
	out := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(out, "Project\tSprints\tFilter\tDays\tPerson\tIssues\tMedian\tSlowest")
	now := time.Now().UTC()
	for _, r := range []struct {
		key, sprint string // none for all issues
		last        int    // or this many closed sprints
		filter      string // instead of a project
		days        int
	}{
		{key: "LARGE", days: 90}, {key: "LARGE", days: 400}, {key: "PLAN", days: 90}, {key: "PLAN", sprint: "Sprint 61", days: 14},
		{key: "PLAN", sprint: "Sprint 30", days: 14}, {key: "PLAN", last: 10, days: 20}, {key: "SMALL1", days: 90},
		{filter: "created >= -90d", days: 90}, {filter: "project = LARGE", days: 90}, {filter: "project = LARGE", days: 400},
		{filter: "project = LARGE AND assignee = currentUser()", days: 400}, {filter: "watcher = currentUser()", days: 90},
	} {
		days, err := reports.Days(now.AddDate(0, 0, 1-r.days).Format(time.DateOnly), now.Format(time.DateOnly), "UTC", now)
		if err != nil {
			return err
		}
		for _, p := range people {
			viewer := auth.User{Administrator: p.admin}
			var project int64
			var sprints []int64
			if err := db.QueryRow(ctx, `SELECT u.account_id, coalesce(p.id, 0), ARRAY(SELECT s.id FROM sprints s WHERE s.project_id = p.id
					AND (s.name = $3 OR $4 > 0 AND s.state = 'closed') ORDER BY s.completed_at DESC NULLS LAST LIMIT greatest($4, 1))
				FROM users u LEFT JOIN projects p ON p.key = $2 WHERE u.email = $1`, p.email, r.key, r.sprint, r.last).Scan(&viewer.AccountID, &project, &sprints); err != nil {
				return err
			}
			var took []time.Duration
			issues := 0
			for range times {
				issues = 0
				count := func(int64, []reports.State) error { issues++; return nil }
				start := time.Now()
				if r.filter != "" {
					err = reports.ReadFilter(ctx, db, viewer, r.filter, days, count)
				} else {
					err = reports.Read(ctx, db, viewer, project, sprints, days, count)
				}
				if err != nil {
					return fmt.Errorf("%s%s: %w", r.key, r.filter, err)
				}
				took = append(took, time.Since(start).Round(time.Millisecond))
			}
			slices.Sort(took)
			fmt.Fprintf(out, "%s\t%d\t%s\t%d\t%s\t%d\t%v\t%v\n", r.key, len(sprints), r.filter, r.days, p.name, issues, took[len(took)/2], took[len(took)-1])
		}
	}
	return out.Flush()
}
