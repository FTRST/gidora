# Components Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Projects have components, issues can have several, and new issues reach the person who looks after them.

**Architecture:** Two tables. `internal/components` has the component itself and its operations. `internal/issues/components.go` puts it on issues, chooses the default assignee and deletes. The project's lock covers both.

**Tech Stack:** Go, pgx, PostgreSQL 18, Vue 3.5, TypeScript, Playwright.

**Spec:** `docs/designs/a7-components.md`

## Global Constraints

- Never run test suites locally. No required test measures time.
- Every query on issues contains `VisibleIssue(`; every query on components `visible_projects(`.
- A component of a hidden project answers like one that doesn't exist.
- Lists read the components of all their issues in one query.

## Review Focus

1. Hidden projects: get, change, delete, replace, JQL, suggestions, `components` when writing (Tasks 1 to 3).
2. Hidden issues: counts, order by `issueCount`, deletion and its answer (Tasks 1 and 2).
3. The default assignee: a lead who left, is inactive, can't be assigned or can't see the level; `null` against `-1`; a required assignee; an action of the workflow (Task 2).
4. `update` with `add` and `remove`, twice the same component, `null`, required fields on moves (Task 2).
5. Deleting while someone gives an issue the component (Task 2).
6. A project without components: no field, also if a screen requires it (Task 2).
7. An upgrade with a default screen without labels (Task 1).
8. Names in Hebrew, of 255 characters, of digits, with quotes, at 320 pixels (Tasks 3 and 4).

---

### Task 1: Components

**Files:** `internal/store/migrations/*_components.sql`, `internal/components/components.go`, `internal/components/routes.go`, `api/operations.json`, `api/overlay.json`, `internal/server/server.go`, `internal/server/components_test.go`, `internal/store/store_test.go`

```go
type Component struct { ID, ProjectID int64; Name, Description string; ... }
func Read(ctx, db metadata.Querier, viewer string, where string, args ...any) ([]Component, error)
func (c Component) Short(origin string) api.ProjectComponent
func Routes(mux *http.ServeMux, accounts *auth.Service, list *projects.Service)
```

- [ ] Assert: create, read, change; name taken in another case, too long, with a line break; an unknown type.
- [ ] Assert: 403 for a member, 404 for an outsider with the same message as a missing one.
- [ ] Assert: lists, pages, `query`, `orderBy`, counts of visible issues only.
- [ ] Assert: an outsider as lead is refused, one who left stays, an empty `leadAccountId` removes.
- [ ] Assert: after an upgrade the default screen has the field after the labels, and others don't.

### Task 2: On issues

**Files:** `internal/issues/components.go`, `issues.go`, `fields.go`, `screens.go`, `history.go`, `custom.go`, `internal/fields/screens.go`

```go
func componentsOf(ctx, db, viewer string, ids []int64) (map[int64][]components.Component, error)
func (i *issue) settleComponents(ctx, tx, u) error
func (i *issue) defaultAssignee(ctx, tx, u, lead string) error
```

- [ ] Assert: set, add and remove by ID and name; a foreign and a hidden component give the same 400.
- [ ] Assert: required on create, edit and moves; no field without components.
- [ ] Assert: each rule, the first by name that works, a level that hides the issue from the lead.
- [ ] Assert: history with IDs, a webhook with the change, none for a deletion.
- [ ] Assert: deletion with a replacement, without, with a foreign one, with a hidden issue, and next to an edit.

### Task 3: Search, import, demo

**Files:** `internal/jql/reference.go`, `internal/search/*.go`, `internal/jira/page.go`, `report.go`, `internal/demo/*`

- [ ] Assert: every operator and its negation, names in two projects, the hidden one, the trash, a name of digits.
- [ ] Assert: an imported issue has its component once, also after a second page with another case.

### Task 4: Web app and mock server

**Files:** `web/src/projects/ComponentsPage.vue`, `web/src/issues/*`, `web/src/search/*`, `web/src/fields/ScreensPage.vue`, `web/mock/*`, `web/e2e/components.spec.ts`

- [ ] Add, change and delete with a replacement; errors beside the field; unsaved changes.
- [ ] Choose components in the form and on the page; the column; the history.
- [ ] A member reads the page without buttons. Empty, failed and missing.
- [ ] English dark, German light and Hebrew light at 320 pixels with axe.
