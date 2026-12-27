package events

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
)

// longestChain is how many rules can follow from one change by a person.
const longestChain = 3

type run struct {
	event int64
	chain []int64
}

type runKey struct{}

// ByRule marks what happens in ctx as done by the last rule in chain, in the run
// for this event. The others in chain led to it.
func ByRule(ctx context.Context, event int64, chain []int64) context.Context {
	return context.WithValue(ctx, runKey{}, run{event, chain})
}

// Rule returns the rule that ctx belongs to, or 0 if a person is doing this.
func Rule(ctx context.Context) int64 {
	r, _ := ctx.Value(runKey{}).(run)
	if len(r.chain) == 0 {
		return 0
	}
	return r.chain[len(r.chain)-1]
}

// startRules queues the event for the rules of the project that wait for it, and
// whose person can see the issue. If they can't see the project any more, the
// event is queued too, because its run then turns the rule off. No rule comes
// twice in a chain, and one run starts another rule only once, however much it does.
func startRules(ctx context.Context, tx pgx.Tx, e Event) error {
	var event string
	switch e.Kind {
	case IssueCreated:
		event = "created"
	case IssueUpdated:
		event = "changed"
	case CommentCreated:
		event = "commented"
	default:
		return nil
	}
	r, _ := ctx.Value(runKey{}).(run)
	if len(r.chain) >= longestChain {
		return nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO automation_events (rule_id, project_id, issue_id, change_id, comment_id, chain, cause)
		SELECT r.id, r.project_id, i.id, nullif($2::bigint, 0), nullif($3::bigint, 0), $4, nullif($5::bigint, 0)
		FROM issues i JOIN automation_rules r ON r.project_id = i.project_id AND r.active
		WHERE i.id = $1 AND i.archived_at IS NULL AND r.id <> ALL($4)
			AND (r.project_id NOT IN (SELECT visible_projects(r.actor)) OR `+access.VisibleIssue("i", "r.actor")+`)
			AND (r.event = $6 OR r.event = 'moved' AND EXISTS (SELECT 1 FROM issue_changes c
				WHERE c.id = $2 AND c.items @? '$[*] ? (@.field == "status" && !exists(@.fieldId))'))
		ORDER BY r.id
		ON CONFLICT (cause, rule_id) DO NOTHING`,
		e.Issue, e.Change, e.Comment, append([]int64{}, r.chain...), r.event, event)
	return err
}
