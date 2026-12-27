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
	fmt.Fprintln(out, "Project\tSprint\tDays\tPerson\tIssues\tMedian\tSlowest")
	for _, r := range []struct {
		key, sprint string
		days        int
	}{{"LARGE", "", 90}, {"LARGE", "", 400}, {"PLAN", "", 90}, {"PLAN", "Sprint 61", 14}, {"PLAN", "Sprint 30", 14}, {"SMALL1", "", 90}} {
		now := time.Now().UTC()
		days, err := reports.Days(now.AddDate(0, 0, 1-r.days).Format(time.DateOnly), now.Format(time.DateOnly), "UTC", now)
		if err != nil {
			return err
		}
		for _, p := range people {
			var viewer auth.User
			var project, sprint int64
			if err := db.QueryRow(ctx, `SELECT u.account_id, p.id, coalesce((SELECT s.id FROM sprints s WHERE s.project_id = p.id AND s.name = $3), 0)
				FROM users u, projects p WHERE u.email = $1 AND p.key = $2`, p.email, r.key, r.sprint).Scan(&viewer.AccountID, &project, &sprint); err != nil {
				return err
			}
			var took []time.Duration
			issues := 0
			for range times {
				issues = 0
				start := time.Now()
				if err := reports.Read(ctx, db, viewer, project, sprint, days, func(int64, []reports.State) error { issues++; return nil }); err != nil {
					return err
				}
				took = append(took, time.Since(start).Round(time.Millisecond))
			}
			slices.Sort(took)
			fmt.Fprintf(out, "%s\t%s\t%d\t%s\t%d\t%v\t%v\n", r.key, r.sprint, r.days, p.name, issues, took[len(took)/2], took[len(took)-1])
		}
	}
	return out.Flush()
}
