# Issue Links Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** People link issues, and nobody learns of a link to an issue that they can't see.

**Architecture:** A link is one row with a source and a destination. `internal/issues` reads and writes links, always through the filter for visible issues. `internal/linktypes` manages kinds.

**Tech Stack:** Go, pgx, PostgreSQL 18, Vue 3.5, TypeScript, Playwright.

**Spec:** `docs/designs/a4-issue-links.md`

## Global Constraints

- Never run test suites locally.
- Every query on issues contains `VisibleIssue(`.
- A hidden issue answers like one that doesn't exist.
- Locks: both projects in ID order, then those of `RequireOnIssue`, then the other issue.

## Review Focus

1. One end in a project, at a level or in a trashed project that the reader can't see: fields, history and its total, `updated`, order of results, JQL, webhooks (Tasks 2 to 4).
2. Two people linking A to B and B to A at once; a kind deleted while someone links with it (Tasks 1 and 2).
3. A kind with equal descriptions, reversed (Task 2).
4. A comment with a visibility that the person may not use: neither link nor comment (Task 2).
5. `update.issuelinks` on a new issue, next to a refused field, and in a move (Task 2).
6. Descriptions with quotes and capitals in JQL; two kinds with the same description (Task 4).
7. Long titles, Hebrew and keys next to punctuation (Task 5).

---

### Task 1: Tables and kinds

**Files:** `internal/store/migrations/*_issue_links.sql`, `internal/linktypes/linktypes.go`, `internal/access/access.go`, `internal/server/issue_links_test.go`

- [ ] Assert: an upgraded database has four kinds, and holders of `EDIT_ISSUES` have `LINK_ISSUES`.
- [ ] Assert: 401, 404 and 400 of each operation; an outsider's list is empty.
- [ ] Assert: deleting a used kind removes its links and writes no history.

### Task 2: Links

**Files:** `internal/issues/links.go`, `issues.go`, `history.go`, `internal/server/version2.go`

```go
type linkType struct { id int64; name, inward, outward string }
func (s *Service) LinkRoutes(mux *http.ServeMux)
func linksOf(ctx, db, viewer, found []issue) (map[int64][]link, error) // only with visible other ends
func lockLinked(ctx, tx, u, projects ...int64) error
func addLink(ctx, tx, u, kind linkType, source, destination issue) (added bool, err error)
```

- [ ] Assert: both ends, both directions, by key and ID, delete from either side.
- [ ] Assert: self, duplicate, reversed duplicate, unknown kind and issue, limit.
- [ ] Assert: an outsider sees nothing in fields, history, total and `updated`; also after a level, the trash and restoring.
- [ ] Assert: opposite links at once both succeed.

### Task 3: Webhooks

**Files:** `internal/server/issue_links_test.go`

- [ ] Assert: both issues send `jira:issue_updated` with the item, without the stored ID.

### Task 4: JQL

**Files:** `internal/jql/*.go`, `internal/search/resolve.go`, `sql.go`

- [ ] Assert: with and without description, `NOT IN`, printing, errors with positions, hidden key like unknown key.

### Task 5: Web app, mock server, demo

**Files:** `web/src/issues/IssueLinks.vue`, `IssuePage.vue`, `IssueHistory.vue`, `web/src/fields/LinkTypesPage.vue`, `web/mock/links.ts`, `web/e2e/issue-links.spec.ts`, `internal/demo/demo.go`

- [ ] Add by key and by title, remove, blocked notice, kinds with a warning about their links.
- [ ] English dark, German light and Hebrew light at 320 pixels with axe.
