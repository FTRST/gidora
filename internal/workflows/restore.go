package workflows

import (
	"context"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/issues"
)

// Repair makes the issues of a project that comes back from the trash fit its
// workflow and the categories of today. It returns the statuses it replaced and
// how many other issues left the backlog. Call LockChanges first.
func Repair(ctx context.Context, tx pgx.Tx, u auth.User, project int64) ([]api.StatusReplacement, int, error) {
	c := newCatalog(ctx, tx, u)
	if err := c.load(false); err != nil {
		return nil, 0, err
	}
	id := strconv.FormatInt(project, 10)
	if c.projects[id] == "" {
		return nil, 0, pgx.ErrNoRows
	}
	steps, err := c.repair(project, 0, 0)
	if err != nil {
		return nil, 0, err
	}
	counts := map[[2]string]int{}
	for s, ids := range steps {
		counts[[2]string{s.from, s.to}] += len(ids)
	}
	out := []api.StatusReplacement{}
	for _, from := range c.order {
		for _, to := range c.order {
			if n := counts[[2]string{from, to}]; n > 0 {
				out = append(out, api.StatusReplacement{From: c.statuses[from].Name, To: c.statuses[to].Name, Issues: n})
			}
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

// ReplaceType settles statuses before the old type is deleted.
func ReplaceType(ctx context.Context, tx pgx.Tx, u auth.User, old, next int) error {
	c := newCatalog(ctx, tx, u)
	if err := c.load(false); err != nil {
		return err
	}
	_, err := c.repair(0, old, next)
	return err
}

func (c *catalog) repair(project int64, old, next int) (map[step][]int64, error) {
	rows, err := c.tx.Query(c.ctx, `SELECT i.id,i.project_id::text,i.type_id::text,i.status_id::text,i.in_backlog AND NOT EXISTS (SELECT 1 FROM sprints s WHERE s.project_id=i.project_id) AND NOT `+issues.Follows("i")+`
 FROM issues i WHERE ($1::bigint=0 OR i.project_id=$1) AND ($2::integer=0 OR i.type_id=$2) AND `+access.VisibleIssue("i", "$3")+` ORDER BY i.id FOR UPDATE OF i`, project, old, c.user.AccountID)
	if err != nil {
		return nil, err
	}
	return c.applySteps(rows, func(i affected) string {
		kind := i.Kind
		if next != 0 {
			kind = strconv.Itoa(next)
		}
		f := c.find(c.effective(i.Project, kind))
		ids := members(f)
		if slices.Contains(ids, i.Status) {
			return i.Status
		}
		for _, id := range ids {
			if c.statuses[id].Category == c.statuses[i.Status].Category {
				return id
			}
		}
		return initialStatus(f)
	})
}

func initialStatus(f *api.JiraWorkflow) string {
	for _, m := range value(f.Transitions) {
		if value(m.Type) == "INITIAL" {
			return value(m.ToStatusReference)
		}
	}
	return ""
}
