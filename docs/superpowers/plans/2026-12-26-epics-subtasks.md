# Epics and Sub-tasks Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Issues have parents on three levels, and nobody learns of a parent or child that they can't see.

**Architecture:** One foreign key on the issue. `internal/issues/parents.go` sets it and checks levels. Triggers keep a sub-task in the place of its parent.

**Tech Stack:** Go, pgx, PostgreSQL 18, Vue 3.5, TypeScript, Playwright.

**Spec:** `docs/designs/a6-epics-subtasks.md`

## Global Constraints

- Never run test suites locally.
- Every query on issues contains `VisibleIssue(`, or is an exception with a reason in `issue_security_sql_test.go`.
- A hidden parent answers like one that doesn't exist, and a hidden child never causes a refusal.
- Lists read parents and sub-tasks in one query each.

## Review Focus

1. Hidden parent or child: `parent`, `subtasks`, history and its total, `parent != X`, `NOT parent = X`, counts, refusals (Tasks 2 to 4).
2. `parent` next to `assignee` by someone who can only assign (Task 2).
3. Level changes with children; a type replaced by one of another level (Tasks 1 and 2).
4. A sub-task of a parent that moves, closes, or completes in a sprint (Task 3).
5. Ranking before and after a family, and with a sub-task as the anchor (Task 3).
6. An upgrade with projects in the trash and a type named Epic (Task 1).
7. Titles in Hebrew, keys next to punctuation, 320 pixels (Task 5).

---

### Task 1: Types

**Files:** `internal/store/migrations/*_epics_subtasks.sql`, `internal/metadata/type.go`, `internal/issuetypes/*.go`, `internal/store/store_test.go`, `internal/server/issue_types_test.go`

- [ ] Assert: old projects offer what they did, new ones also Epic and Sub-task; a taken name gets a number.
- [ ] Assert: `type` against `hierarchyLevel`, no scheme with only sub-tasks, no replacement of another level, `getHierarchy`.

### Task 2: Parents

**Files:** `internal/issues/parents.go`, `issues.go`, `security.go`, `internal/server/parents_test.go`

```go
func (in *input) takeParent() (*string, error)
func (i *issue) settleParent(ctx, tx, u, before issue, name *string) ([]Change, error)
func parentsOf(ctx, db, viewer, found []issue) (map[int64]issue, error)
func subtasksOf(ctx, db, viewer, found []issue) (map[int64][]issue, error)
```

- [ ] Assert: create, change and remove by ID and key; each wrong level; another project; itself.
- [ ] Assert: 400, 403 and 204 when deleting a parent; an epic leaves its issues.
- [ ] Assert: what an outsider to a security level sees, and that the hidden child stays.

### Task 3: Places

**Files:** `internal/issues/rank.go`, `sprints.go`, `estimates.go`, `internal/boards/*.go`, `internal/workflows/status.go`

- [ ] Assert: sub-tasks follow into a sprint, the backlog and out of a completed sprint.
- [ ] Assert: they are on the board, but not in lists for planning, counts and sums.
- [ ] Assert: order of families after ranking; 400 for a sub-task by itself.

### Task 4: JQL and epics

**Files:** `internal/jql/reference.go`, `internal/search/*.go`, `internal/boards/epics.go`

- [ ] Assert: every operator, negation, a hidden parent, sorting refused, suggestions.
- [ ] Assert: list, `done`, paging, moving and removing with permissions.

### Task 5: Web app, mock server, demo

**Files:** `web/src/issues/*`, `web/src/boards/BoardCards.vue`, `BacklogPage.vue`, `web/src/search/*`, `web/src/fields/IssueTypesPage.vue`, `web/mock/*`, `web/e2e/epics.spec.ts`, `internal/demo/*`

- [ ] Add a sub-task, choose and remove an epic, open sub-tasks of a finished parent.
- [ ] Create a sub-task from the form; tags on both pages; a type with a level.
- [ ] English dark, German light and Hebrew light at 320 pixels with axe.
