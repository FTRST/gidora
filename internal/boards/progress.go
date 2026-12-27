package boards

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/reports"
)

// velocitySprints is how many closed sprints the velocity shows.
const velocitySprints = 10

// velocity says what was planned and finished in the last closed sprints of a project, the
// oldest first, with the numbers of their reports. See docs/designs/r3-progress-reports.md.
func (s *Service) velocity(w http.ResponseWriter, r *http.Request, u auth.User) error {
	project, err := s.project(r, u)
	if err != nil {
		return err
	}
	ctx := r.Context()
	field, err := s.estimateField(ctx, u, project)
	if err != nil {
		return err
	}
	out := api.Velocity{Sprints: []api.VelocitySprint{}}
	if field != nil {
		out.Field = &api.EstimateField{Id: field.Key(), Name: field.Name}
	}
	sprints, err := issues.ReadSprints(ctx, s.DB, u, `AND s.project_id = $2 AND s.state = 'closed'
		ORDER BY s.completed_at DESC NULLS LAST, s.id DESC LIMIT $3`, project, velocitySprints)
	if err != nil {
		return err
	}
	slices.Reverse(sprints)
	ids := make([]int64, len(sprints))
	for n, sprint := range sprints {
		ids[n] = sprint.ID
	}
	started, err := s.started(ctx, u, ids)
	if err != nil {
		return err
	}

	// The states to ask for: at the start and the end of each sprint, as far as they are known.
	starts, moments := make([]*time.Time, len(sprints)), []time.Time{}
	for n, sprint := range sprints {
		if sprint.Completed == nil {
			continue
		}
		moments = append(moments, *sprint.Completed)
		if starts[n], _ = began(sprint, started[sprint.ID], *sprint.Completed); starts[n] != nil {
			moments = append(moments, *starts[n])
		}
	}
	slices.SortFunc(moments, time.Time.Compare)
	at := func(moment time.Time) int {
		n, _ := slices.BinarySearchFunc(moments, moment, time.Time.Compare)
		return n
	}
	planned, finished := make([]work, len(sprints)), make([]work, len(sprints))
	if len(moments) > 0 {
		err = reports.Read(ctx, s.DB, u, project, ids, moments, func(_ int64, states []reports.State) error {
			for _, state := range states {
				if state.Unsure.Status || state.Unsure.Sprint || state.Unsure.Estimate {
					out.Guessed = true
				}
			}
			for n, sprint := range sprints {
				if sprint.Completed == nil {
					continue
				}
				if starts[n] != nil {
					if state := states[at(*starts[n])]; state.Sprint == sprint.ID {
						planned[n].add(state.Estimate)
					}
				}
				if state := states[at(*sprint.Completed)]; state.Sprint == sprint.ID && state.Status.Category == metadata.Finished {
					finished[n].add(state.Estimate)
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	for n, sprint := range sprints {
		entry := api.VelocitySprint{Sprint: sprint.API(s.Auth.Origin(r))}
		if starts[n] != nil {
			entry.Planned = new(planned[n].api(field != nil))
		}
		if sprint.Completed != nil {
			entry.Finished = new(finished[n].api(field != nil))
		}
		out.Sprints = append(out.Sprints, entry)
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

// started returns the moments when someone started these sprints, where they are known.
func (s *Service) started(ctx context.Context, u auth.User, sprints []int64) (map[int64]*time.Time, error) {
	rows, err := s.DB.Query(ctx, `SELECT id, started_at FROM sprints
		WHERE id = ANY($1) AND project_id IN (SELECT visible_projects($2))`, sprints, u.AccountID)
	if err != nil {
		return nil, err
	}
	out := map[int64]*time.Time{}
	var id int64
	var at *time.Time
	_, err = pgx.ForEachRow(rows, []any{&id, &at}, func() error {
		out[id] = at
		return nil
	})
	return out, err
}

// statusHistory says how many issues of a project were in each status, and in each category
// of statuses, at the end of each day.
func (s *Service) statusHistory(w http.ResponseWriter, r *http.Request, u auth.User) error {
	project, err := s.project(r, u)
	if err != nil {
		return err
	}
	ctx := r.Context()
	now, err := reports.Now(ctx, s.DB)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	days, moments, err := reports.Period(q.Get("from"), q.Get("to"), q.Get("timeZone"), now)
	if err != nil {
		return err
	}
	order, err := metadata.ProjectStatuses(ctx, s.DB, u.AccountID, project)
	if err != nil {
		return err
	}
	place := map[int]int{} // in the workflow, from 1
	for n, status := range order {
		place[status.ID] = n + 1
	}

	type line struct {
		reports.Status
		seen   int // the last day on which it had issues
		counts []int
	}
	// An import can bring statuses that have only a name.
	type key struct {
		id   int
		name string
	}
	lines := map[key]*line{}
	categories := map[metadata.Category][]int{}
	for _, category := range metadata.Categories {
		categories[category] = make([]int, len(days))
	}
	out := api.StatusHistory{Days: days, Categories: []api.CategoryCounts{}, Statuses: []api.StatusCounts{}}
	err = reports.Read(ctx, s.DB, u, project, nil, moments[1:], func(_ int64, states []reports.State) error {
		var l *line
		var category []int
		for n, state := range states {
			if !state.Exists {
				continue
			}
			out.Guessed = out.Guessed || state.Unsure.Status
			// Most days are like the one before, so look up only what changed.
			if l == nil || state.Status != states[n-1].Status {
				k := key{id: state.Status.ID}
				if k.id == 0 {
					k.name = state.Status.Name
				}
				if lines[k] == nil {
					lines[k] = &line{counts: make([]int, len(days)), seen: -1}
				}
				if categories[state.Status.Category] == nil {
					categories[state.Status.Category] = make([]int, len(days))
				}
				l, category = lines[k], categories[state.Status.Category]
			}
			// A deleted status can have had several names.
			if n > l.seen {
				l.Status, l.seen = state.Status, n
			}
			l.counts[n]++
			category[n]++
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, category := range metadata.Categories {
		out.Categories = append(out.Categories, api.CategoryCounts{Category: api.CategoryCountsCategory(category), Counts: categories[category]})
	}
	if counts := categories[""]; counts != nil {
		out.Categories = append(out.Categories, api.CategoryCounts{Category: api.CategoryCountsCategoryUnknown, Counts: counts})
	}
	sorted := make([]*line, 0, len(lines))
	for _, l := range lines {
		sorted = append(sorted, l)
	}
	// As in the workflow. Those that it doesn't have any more come last.
	slices.SortFunc(sorted, func(a, b *line) int {
		last := len(order) + 1
		return cmp.Or(cmp.Compare(cmp.Or(place[a.ID], last), cmp.Or(place[b.ID], last)), cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	for _, l := range sorted {
		entry := api.StatusCounts{Name: l.Name, Counts: l.counts}
		if l.ID != 0 {
			entry.Id = new(strconv.Itoa(l.ID))
		}
		out.Statuses = append(out.Statuses, entry)
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}
