package boards

import (
	"context"
	"errors"
	"math/big"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/notifications"
	"github.com/occupysaas/gidora/internal/reports"
)

// work adds up issues.
type work struct {
	issues, missing int
	sum             big.Rat
}

func (w *work) add(estimate *big.Rat) {
	w.issues++
	if estimate == nil {
		w.missing++
	} else {
		w.sum.Add(&w.sum, estimate)
	}
}

func (w *work) api(estimated bool) api.SprintWork {
	out := api.SprintWork{Issues: w.issues}
	if estimated {
		out.Estimate, out.Missing = decimal(&w.sum), &w.missing
	}
	return out
}

// decimal writes an estimate or a sum of them exactly.
func decimal(n *big.Rat) *string {
	places, _ := n.FloatPrec()
	return new(n.FloatString(places))
}

type progress struct{ open, finished work }

func (p *progress) api(estimated bool) *api.SprintProgress {
	return &api.SprintProgress{Open: p.open.api(estimated), Finished: p.finished.api(estimated)}
}

// began returns when a sprint began, or nil if nobody knows. recorded says whether that is
// the moment when someone started it, and not only its start date.
func began(sprint issues.Sprint, started *time.Time, until time.Time) (start *time.Time, recorded bool) {
	start, recorded = started, started != nil
	if start == nil {
		start = sprint.Start
	}
	if start == nil || !start.Before(until) {
		return nil, false
	}
	return start, recorded
}

// sprintReport says how the work in a sprint went, day by day, and for a closed one what
// became of its issues. See docs/designs/r2-sprint-reports.md.
func (s *Service) sprintReport(w http.ResponseWriter, r *http.Request, u auth.User) error {
	sprint, err := s.findSprint(r, u)
	if err != nil {
		return err
	}
	name := r.URL.Query().Get("timeZone")
	zone, known := notifications.Zone(name)
	if !known {
		return httpapi.Invalid(map[string]string{"timeZone": "Send a time zone, such as Europe/Berlin."})
	}
	ctx := r.Context()
	out := api.SprintReport{Sprint: sprint.API(s.Auth.Origin(r)), Days: []api.SprintReportDay{}}
	var start *time.Time
	var until time.Time // by the clock that writes the history
	err = s.DB.QueryRow(ctx, `SELECT p.key, s.started_at, clock_timestamp() FROM sprints s JOIN projects p ON p.id = s.project_id
		WHERE s.id = $1 AND p.id IN (SELECT visible_projects($2))`, sprint.ID, u.AccountID).Scan(&out.ProjectKey, &start, &until)
	if errors.Is(err, pgx.ErrNoRows) {
		return issues.ErrNoSprint
	}
	if err != nil {
		return err
	}
	field, err := s.estimateField(ctx, u, sprint.ProjectID)
	if err != nil {
		return err
	}
	if field != nil {
		out.Field = &api.EstimateField{Id: field.Key(), Name: field.Name}
	}
	without := func(why api.SprintReportNoBurndown) { out.NoBurndown = &why }
	closed := sprint.State == api.SprintStateClosed
	if sprint.State == api.SprintStateFuture || closed && sprint.Completed == nil {
		without(api.SprintReportNoBurndownUnknown)
		if !closed {
			without(api.SprintReportNoBurndownNotStarted)
		}
		httpapi.JSON(w, http.StatusOK, out)
		return nil
	}
	if closed {
		until = *sprint.Completed
	}
	start, out.Recorded = began(sprint, start, until)

	// The states to ask for: at the start if that is known, at the end of each day, and at the end.
	moments := []time.Time{until}
	if start == nil {
		without(api.SprintReportNoBurndownUnknown)
	} else {
		out.Start = new(start.UTC().Format("2006-01-02T15:04:05.000Z07:00"))
		first, last := dayOf(*start, zone), dayOf(until.Add(-1), zone)
		if sprint.End != nil {
			if planned := dayOf(*sprint.End, zone); !planned.Before(first) {
				out.PlannedDay = new(planned.Format(time.DateOnly))
				if planned.After(last) {
					last = planned
				}
			}
		}
		if last.Before(first.AddDate(0, 0, reports.MaxDays)) {
			ends, err := reports.Days(first.Format(time.DateOnly), last.Format(time.DateOnly), name, until)
			if err != nil {
				return err
			}
			for day := first; !day.After(last); day = day.AddDate(0, 0, 1) {
				out.Days = append(out.Days, api.SprintReportDay{Day: day.Format(time.DateOnly)})
			}
			moments = append([]time.Time{*start}, ends...)
		} else {
			without(api.SprintReportNoBurndownTooLong)
			moments = []time.Time{*start, until}
		}
	}

	totals := make([]progress, len(moments))
	var found []entry
	err = reports.Read(ctx, s.DB, u, sprint.ProjectID, []int64{sprint.ID}, moments, func(id int64, states []reports.State) error {
		e := entry{id: id, added: start != nil, outcome: api.Removed}
		seen := false
		for n, state := range states {
			if state.Unsure.Status || state.Unsure.Sprint || state.Unsure.Estimate {
				out.Guessed = true
			}
			if state.Sprint != sprint.ID {
				continue
			}
			seen, e.estimate = true, state.Estimate
			part, outcome := &totals[n].open, api.Unfinished
			if state.Status.Category == metadata.Finished {
				part, outcome = &totals[n].finished, api.Finished
			}
			part.add(state.Estimate)
			if n == 0 {
				e.added = false
			}
			if n == len(states)-1 {
				e.outcome = outcome
			}
		}
		if seen {
			found = append(found, e)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if out.NoBurndown == nil {
		out.AtStart = totals[0].api(field != nil)
		for n := range totals[1:] {
			out.Days[n].Progress = totals[n+1].api(field != nil)
		}
	}
	if closed {
		if err := s.listReport(ctx, u, sprint.ProjectID, &out, found, start != nil); err != nil {
			return err
		}
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

// entry is what became of an issue in a sprint.
type entry struct {
	id       int64
	added    bool // after the sprint began
	outcome  api.SprintReportIssueOutcome
	estimate *big.Rat // when it was last seen in the sprint
}

// listReport fills in the issues of a closed sprint with their names of today. began says
// whether anyone knows what was there at the start.
func (s *Service) listReport(ctx context.Context, u auth.User, project int64, out *api.SprintReport, found []entry, began bool) error {
	ids := make([]int64, len(found))
	for n, e := range found {
		ids[n] = e.id
	}
	names := map[int64]api.SprintReportIssue{}
	err := reports.InTime(ctx, s.DB, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT i.id, i.id::text, p.key || '-' || i.number, i.summary FROM issues i JOIN projects p ON p.id = i.project_id
			WHERE i.id = ANY($2) AND i.project_id = $3 AND `+access.VisibleIssue("i", "$1"), u.AccountID, ids, project)
		if err != nil {
			return err
		}
		var id int64
		var i api.SprintReportIssue
		_, err = pgx.ForEachRow(rows, []any{&id, &i.Id, &i.Key, &i.Summary}, func() error {
			names[id] = i
			return nil
		})
		return err
	})
	if err != nil {
		return err
	}
	var finished, unfinished, added, removed work
	outcomes := map[api.SprintReportIssueOutcome]*work{api.Finished: &finished, api.Unfinished: &unfinished, api.Removed: &removed}
	list := []api.SprintReportIssue{}
	for _, e := range found {
		i, visible := names[e.id]
		if !visible {
			continue // It was hidden or deleted just now.
		}
		i.Added, i.Outcome = e.added, e.outcome
		if out.Field != nil && e.estimate != nil {
			i.Estimate = decimal(e.estimate)
		}
		list = append(list, i)
		outcomes[e.outcome].add(e.estimate)
		if e.added {
			added.add(e.estimate)
		}
	}
	estimated := out.Field != nil
	out.Issues = &list
	out.Totals = &api.SprintTotals{Finished: finished.api(estimated), Unfinished: unfinished.api(estimated)}
	if began {
		out.Totals.Added, out.Totals.Removed = new(added.api(estimated)), new(removed.api(estimated))
	}
	return nil
}

// dayOf returns the day of a moment in a time zone, as its midnight in UTC.
func dayOf(moment time.Time, zone *time.Location) time.Time {
	year, month, day := moment.In(zone).Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}
