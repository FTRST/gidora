package automation

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/notifications"
	"github.com/occupysaas/gidora/internal/search"
)

const mostIssues = 100

var quarterHour = regexp.MustCompile(`^([01][0-9]|2[0-3]):(00|15|30|45)$`)

func (r *rule) setNext(now time.Time, errs map[string]string) {
	r.nextRun = nil
	if r.event != "scheduled" {
		if r.schedule != nil {
			errs["schedule"] = "Only scheduled rules can have a schedule."
		}
		return
	}
	if r.jql == "" {
		errs["jql"] = "Enter a JQL query for the schedule."
	}
	s := r.schedule
	if s == nil {
		errs["schedule"] = "Choose a schedule."
		return
	}
	zone, ok := notifications.Zone(s.TimeZone)
	if !ok {
		errs["timeZone"] = "Choose an IANA time zone."
	}
	if !quarterHour.MatchString(s.Time) {
		errs["time"] = "Choose a quarter hour, such as 08:15."
	}
	var days []time.Weekday
	for day := time.Sunday; day <= time.Saturday; day++ {
		if slices.Contains(s.Days, api.AutomationScheduleDays(strings.ToLower(day.String()))) {
			days = append(days, day)
		}
	}
	if len(days) == 0 || len(days) != len(s.Days) {
		errs["days"] = "Choose one or more different days of the week."
	}
	if len(errs) == 0 && r.active {
		r.nextRun = new(notifications.NextOn(zone, days, s.Time, now))
	}
}

// enqueueSchedule holds the project lock. Check again after taking it, since
// another server may already have advanced the clock.
func (s *Service) enqueueSchedule(ctx context.Context, tx pgx.Tx, project int64) error {
	var id int64
	var now time.Time
	err := tx.QueryRow(ctx, `SELECT id, clock_timestamp() FROM automation_rules r
		WHERE project_id = $1 AND next_run <= now()
			AND NOT EXISTS (SELECT FROM automation_events WHERE rule_id = r.id)
		ORDER BY next_run, id LIMIT 1`, project).Scan(&id, &now)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	r, reason, problem, err := s.load(ctx, tx, event{project: project, rule: id})
	if err != nil {
		return err
	}
	if reason != "" {
		return stop(ctx, tx, id, reason, problem)
	}
	found, problem, err := search.ProjectMatches(ctx, tx, r.person, project, r.jql, mostIssues+1, false)
	if err != nil {
		return err
	}
	if problem != "" {
		return stop(ctx, tx, id, "invalidQuery", problem)
	}
	ids := make([]int64, len(found))
	for i, m := range found {
		ids[i] = m.ID
	}
	if len(ids) > 0 {
		_, err = tx.Exec(ctx, `INSERT INTO automation_events (rule_id, project_id, issue_id, chain, limited_by)
			SELECT $1, $2, issue, '{}', CASE WHEN n = $4 AND cardinality($3::bigint[]) > $4 THEN $3 END
			FROM unnest($3::bigint[]) WITH ORDINALITY AS chosen(issue, n)
			WHERE $2::bigint IN (SELECT visible_projects($5)) AND n <= $4 ORDER BY n`, id, project, ids, mostIssues, r.person.AccountID)
		if err != nil {
			return err
		}
	}
	errs := map[string]string{}
	r.setNext(now, errs)
	if len(errs) > 0 {
		return errors.New("invalid stored schedule")
	}
	// Never commit a selection without advancing its clock.
	return tx.QueryRow(ctx, `UPDATE automation_rules SET next_run = $2
		WHERE id = $1 AND project_id IN (SELECT visible_projects($3)) RETURNING id`, id, r.nextRun, r.person.AccountID).Scan(&id)
}

func scheduledTrial(ctx context.Context, tx pgx.Tx, r rule, out *api.AutomationTrial) error {
	found, problem, err := search.ProjectMatches(ctx, tx, r.person, r.project, r.jql, 5, true)
	if err != nil {
		return err
	}
	if problem != "" {
		out.Problem = &problem
		return errTried
	}
	keys := make([]string, len(found))
	var total int64
	for i, m := range found {
		keys[i] = m.Key
		total = m.Total
	}
	out.Total, out.Keys, out.Matches = &total, &keys, total > 0
	return errTried
}
