# Comment and Resolution During a Move Implementation Plan

**Goal:** One transition request saves status, comment, resolution and history together, and administrators manage resolutions.

**Architecture:** `resolutions` and `issue_resolutions` tables. `internal/metadata` reads and locks resolutions. `internal/issues` stores them with moves and inserts comments. `internal/resolutions` answers the administration operations. The web app renders both in the existing move dialog.

**Spec:** `docs/designs/s8-comments-on-moves.md`

## Global Constraints

- Never run test suites locally. Allowed: `gofmt -l`, `go vet ./...`, `go build`, and in `web/`: `typecheck`, `check:ui`, `check:locales`, `build`, `npx playwright test --list`.
- Lock order: workflow change lock, projects, permission and security schemes, groups, roles, screen revision, issue or workflow, resolutions.
- SQL that reads issues contains `VisibleIssue(`.
- No new dependencies. Every text in five languages.

## Review Focus

1. Security: a comment by someone who may not comment, or whose move ends their own access (the comment is inserted before the issue changes).
2. A resolution deleted while an issue moves to it: the move gets 400 or the issue ends with the replacement, never 500.
3. No path changes a status category without settling the resolution: moves, new issues, category edits, workflow edits, restored projects, import.
4. Existing finished issues keep "Done", also in the trash and in projects that administrators have not opened.
5. One message for each person and move, also when they turned off status messages.
6. Comment and Resolution on an assigned screen never block creating or editing.

## Tasks

### 1: Storage and contract
Files: `internal/store/migrations/0040_resolutions.sql`, `api/operations.json`, `internal/metadata/resolution.go`, `internal/store/store_test.go`.

```go
type Resolution struct { Entry; Default bool }
func ReadResolutions(ctx context.Context, db Querier) ([]Resolution, error) // by position, then ID
func LockResolutions(ctx context.Context, tx pgx.Tx, change bool) ([]Resolution, error)
func FindResolution(all []Resolution, id, name string) (Resolution, bool)
func (e Entry) ResolutionAPI(origin string) *api.Resolution // nil without an ID
```

Test `TestResolutionsMigration`: a finished issue has "Done", others none, also in the trash. `updated_at` is unchanged and there is no history.

### 2: Resolution follows the status
Files: `internal/issues/{issues,fields,history,resolution}.go`, `internal/workflows/{status,restore}.go`, `internal/search/{sql,resolve}.go`.

```go
func SettleResolutions(ctx context.Context, tx pgx.Tx, u auth.User, which string, arg any) error
```

Test `TestResolutionFollowsStatus`: set on entry, kept between finished statuses, cleared on leaving, in history. Changing a category settles issues.

### 3: Comment and resolution in a move
Files: `internal/issues/{transitions,screens,comments}.go`, `internal/comments/comments.go`, `internal/notifications/notifications.go`, `internal/fields/screens.go`, `internal/server/version2.go`.

Tests `TestCommentOnMove`, `TestResolutionOnMove`, `TestCommentOnMoveNotifies`: status, comment, resolution and one history entry after a move. After each refusal none of them. Required values. Metadata depends on the target and the permission.

### 4: Administration
Files: `internal/resolutions/resolutions.go`, `internal/server/server.go`.

Tests `TestResolutions`, `TestDeleteResolutionDuringMoves`: rights, names, order, default, 303, 409 for the trash.

### 5: Import
Files: `internal/jira/{page,report,content}.go`, `docs/designs/jira-import.md`. Extend `jira_import_test.go`: "Fixed" is kept on a finished issue.

### 6: Web
Files: `web/src/issues/{IssueDialog,TransitionDialog,choices,IssueHistory,IssuePage}`, `web/src/fields/ScreensPage.vue`, `web/src/resolutions/ResolutionsPage.vue`, `web/src/router.ts`, `web/mock/*`, five locale files. Tests: `web/mock/server.test.ts`, `web/e2e/move-comments.spec.ts`, `web/e2e/resolutions.spec.ts`.

### 7: Documents and checks
`docs/compat/{decisions,clients}.md`, `docs/known-gaps.md`, `CHANGELOG.md`, then all allowed checks.
