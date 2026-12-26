# Comments for a Role or Group Implementation Plan

**Goal:** A comment can be limited to a project role or a group, and nobody else can tell that it exists.

**Architecture:** Three nullable columns on `comments`. `access.VisibleComment` is the only rule. `internal/issues` reads and checks a chosen limit for comments and moves. `internal/notifications` filters and deletes messages. The web app has one control for the comment form and the move dialog.

**Spec:** `docs/designs/p11-private-comments.md`

## Global Constraints

- Never run test suites locally. Allowed: `gofmt -l`, `go vet ./...`, `go build`, and in `web/`: `typecheck`, `check:ui`, `check:locales`, `build`, `npx playwright test --list`.
- Lock order: workflow change lock, projects, permission and security schemes, groups, roles, screen revision, issue or workflow, resolutions.
- SQL that reads issues contains `VisibleIssue(`. SQL that reads comments also contains `VisibleComment(`.
- No new dependencies. Every text in five languages. Don't touch `internal/boards` or `web/src/boards`.

## Review Focus

1. Any statement or page that shows a comment, a count or a message without the condition.
2. Different answers for hidden and missing comments, and the issue's update time.
3. A limit that is dropped silently: unknown keys, an edit without `visibility`, a move, version 2, the import.
4. Messages after a change of readers: none left, none old, none sent.
5. Deleting a role or group never opens a comment, also with a replacement.
6. Leaving a role or group while writing.

## Tasks

### 1: Storage and rule
Files: `internal/store/migrations/0043_private_comments.sql`, `internal/access/{comments,access}.go`, `internal/store/store_test.go`, `internal/server/private_comments_sql_test.go`.

```go
func VisibleComment(comment, issue, viewer string) string // with VisibleIssue, never NULL
func RequireOnIssue(ctx, tx, viewer, project, issue, need, groups ...string) (Grants, error)
```

Tests `TestPrivateCommentsMigration`: existing comments stay open, a deleted role or group leaves the type. `TestCommentVisibilitySQL`: every statement has the condition.

### 2: Read, add, edit and delete
Files: `api/overlay.json`, `internal/issues/comments.go`, `internal/comments/comments.go`.

```go
type NewComment struct { Body json.RawMessage; Visibility *Visibility } // nil: not mentioned
func (v *Visibility) Limits(ctx, tx, u, project, field) (Limits, error)
func AddComment(ctx, tx, u, issueID, body, limits) (id int64, err error)
func LimitComment(ctx, tx, u, id, limits) error
```

Tests `TestLimitedCommentReaders`, `TestLimitedCommentChoices`, `TestChangeCommentReaders`, `TestLeaveDuringLimitedComment`, `TestLimitedCommentVersion2`.

### 3: Moves, watching, messages and email
Files: `internal/issues/{fields,transitions,issues,watchers}.go`, `internal/notifications/{notifications,email}.go`.

```go
func Forget(ctx context.Context, tx pgx.Tx, actor string, commentID int64) error
```

Tests `TestLimitedCommentOnMove`: others hear of the status only. `TestLimitedCommentEmails`: none after narrowing or leaving.

### 4: Roles, groups and import
Files: `internal/{users/groups,projects/role_admin}.go`, `internal/jira/*.go`.

Tests `TestDeleteCommentReaders`: closed, also with a replacement and a new role of the same name. `TestImportLimitedComments`, `TestFindings`: matched or left behind, and counted.

### 5: Web
Files: `web/src/issues/{CommentReaders,CommentForm,IssueComments,IssueDialog,TransitionDialog}.vue`, `web/src/issues/readers.ts`, `web/src/people/{GroupsPage,RolesPage}.vue`, `web/src/locales/*.json`, `web/mock/*.ts`.

Tests `web/mock/server.test.ts`, `web/e2e/private-comments.spec.ts`: add, edit, open, move, a second person who sees nothing, a refusal, three languages at 320 pixels.

### 6: Documents
Files: `CHANGELOG.md`, `docs/known-gaps.md`, `docs/compat/{decisions,clients}.md`, `docs/designs/jira-import.md`.
