// Package events remembers what happened for webhooks and rules. It only writes
// the queues. Packages webhooks and automation read them, and import the packages
// that call this one.
package events

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
)

// The names follow the public documentation.
const (
	IssueCreated       = "jira:issue_created"
	IssueUpdated       = "jira:issue_updated"
	IssueDeleted       = "jira:issue_deleted"
	WorklogCreated     = "worklog_created"
	WorklogUpdated     = "worklog_updated"
	WorklogDeleted     = "worklog_deleted"
	CommentCreated     = "comment_created"
	CommentUpdated     = "comment_updated"
	CommentDeleted     = "comment_deleted"
	AttachmentCreated  = "attachment_created"
	AttachmentDeleted  = "attachment_deleted"
	SprintCreated      = "sprint_created"
	SprintUpdated      = "sprint_updated"
	SprintStarted      = "sprint_started"
	SprintClosed       = "sprint_closed"
	SprintDeleted      = "sprint_deleted"
	ProjectCreated     = "project_created"
	ProjectUpdated     = "project_updated"
	ProjectSoftDeleted = "project_soft_deleted"
	ProjectRestored    = "project_restored_deleted"
	ProjectArchived    = "project_archived"
	ProjectUnarchived  = "project_restored_archived"
	ProjectDeleted     = "project_deleted"
)

// All lists every kind of event.
var All = []string{
	IssueCreated, IssueUpdated, IssueDeleted, CommentCreated, CommentUpdated, CommentDeleted, WorklogCreated, WorklogUpdated, WorklogDeleted, AttachmentCreated, AttachmentDeleted,
	SprintCreated, SprintUpdated, SprintStarted, SprintClosed, SprintDeleted,
	ProjectCreated, ProjectUpdated, ProjectArchived, ProjectUnarchived, ProjectSoftDeleted, ProjectRestored, ProjectDeleted,
}

// Event names what happened by ID. The webhook's owner may not be allowed to see
// it, so its text is written when it is sent.
type Event struct {
	Kind, Actor string
	// One of these says what it is about.
	Issue, Sprint, Project int64
	// More about an issue.
	Change, Comment, Attachment, Worklog int64
	// Body is what to say about something that is being deleted. It becomes JSON.
	Body any
	// Webhook limits it to one webhook. 0 is for all.
	Webhook int64
}

// Owned is SQL for the webhooks w that work, with their owner o.
const Owned = `webhooks w JOIN users o ON o.account_id = w.owner AND o.active AND o.administrator AND w.active`

// Queue runs in the transaction of the change, with the issue or project locked,
// so that events about it are in order. Run it before deleting a comment.
func Queue(ctx context.Context, tx pgx.Tx, e Event) error {
	if _, ok := BulkJob(ctx); ok {
		return nil
	}
	if err := startRules(ctx, tx, e); err != nil {
		return err
	}
	about := fmt.Sprintf("project %d", e.Project)
	if e.Issue != 0 {
		about = fmt.Sprintf("issue %d", e.Issue)
	} else if e.Sprint != 0 {
		about = fmt.Sprintf("sprint %d", e.Sprint)
	}
	// Nobody can check later who was allowed to see a comment that is gone. A
	// webhook that is locked is just being deleted.
	_, err := tx.Exec(ctx, `INSERT INTO webhook_events (webhook_id, kind, actor, about, project_id, issue_id, change_id, comment_id, attachment_id, sprint_id, body, worklog_id)
		SELECT w.id, $1, $2, $3, nullif($4::bigint, 0), nullif($5::bigint, 0), nullif($6::bigint, 0), nullif($7::bigint, 0), nullif($8::bigint, 0), nullif($9::bigint, 0), $10, nullif($12::bigint, 0)
		FROM `+Owned+`
		WHERE $1 = ANY(w.events) AND $11::bigint IN (0, w.id)
			AND ($1 <> '`+CommentDeleted+`' OR EXISTS (SELECT 1 FROM comments c JOIN issues i ON i.id = c.issue_id
				WHERE c.id = $7 AND `+access.VisibleIssue("i", "w.owner")+` AND `+access.VisibleComment("c", "i", "w.owner")+`))
		FOR KEY SHARE OF w SKIP LOCKED`,
		e.Kind, e.Actor, about, e.Project, e.Issue, e.Change, e.Comment, e.Attachment, e.Sprint, e.Body, e.Webhook, e.Worklog)
	return err
}

type bulkKey struct{}

// InBulk suppresses rules and webhooks. Zero also silences notifications.
func InBulk(ctx context.Context, job int64) context.Context {
	return context.WithValue(ctx, bulkKey{}, job)
}

func BulkJob(ctx context.Context) (int64, bool) {
	id, ok := ctx.Value(bulkKey{}).(int64)
	return id, ok
}
