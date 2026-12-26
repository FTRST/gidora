package workflows

import (
	"context"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/metadata"
)

// Repair makes the issues of a project that comes back from the trash fit its
// workflow and the categories of today. It returns the statuses it replaced and
// how many other issues left the backlog. Call LockChanges first.
func Repair(ctx context.Context, tx pgx.Tx, u auth.User, project int64) ([]api.StatusReplacement, int, error) {
	c := catalog{ctx: ctx, tx: tx, user: u, projects: map[string]string{}, statuses: map[string]metadata.Status{}}
	if err := c.load(false); err != nil {
		return nil, 0, err
	}
	id := strconv.FormatInt(project, 10)
	flow := c.find(c.projects[id])
	if flow == nil {
		return nil, 0, pgx.ErrNoRows
	}
	var initial string
	for _, m := range value(flow.Transitions) {
		if value(m.Type) == "INITIAL" {
			initial = value(m.ToStatusReference)
		}
	}
	replacements := map[string]string{}
	for _, status := range c.order {
		replacements["/"+status] = initial
	}
	steps, err := c.replace(id, *flow.Id, members(flow), replacements)
	if err != nil {
		return nil, 0, err
	}
	counts := map[string]int{}
	for s, ids := range steps {
		counts[s.from] += len(ids)
	}
	out := []api.StatusReplacement{}
	for _, status := range c.order {
		if counts[status] > 0 {
			out = append(out, api.StatusReplacement{From: c.statuses[status].Name, To: c.statuses[initial].Name, Issues: counts[status]})
		}
	}
	left, err := c.leaveBacklog(0, project)
	if err != nil {
		return nil, 0, err
	}
	// A status can have changed its category meanwhile.
	err = issues.SettleResolutions(ctx, tx, u, "i.project_id = $3", project)
	return out, left, err
}
