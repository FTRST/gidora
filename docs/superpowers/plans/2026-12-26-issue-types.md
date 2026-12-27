# Issue Types Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Server administrators define issue types and choose which ones a project offers.

**Architecture:** Types and schemes are rows. `internal/metadata` reads them for everyone else, `internal/issuetypes` changes them. One advisory lock keeps an issue from getting a type that is leaving its project.

**Tech Stack:** Go, pgx, PostgreSQL 18, Vue 3.5, TypeScript, Playwright.

**Spec:** `docs/designs/a5-issue-types.md`

## Global Constraints

- Never run test suites locally.
- Types 1, 2 and 3 keep their IDs and are translated while unchanged.
- An issue's type is always one that its project offers.
- A type that someone can't see answers like one that doesn't exist.
- Locks: ..., screens, issue and workflow, issue types, resolutions.

## Review Focus

1. An issue created or edited while its type leaves the scheme, or the project gets another scheme (Tasks 2 and 3).
2. Deleting a type that a field context is only for must not make the context count for all types (Task 2).
3. Names of types in private projects: lists, by ID, JQL errors, suggestions, alternatives (Tasks 1 and 4).
4. A type named "10001" or differing from another only in case (Tasks 2 and 4).
5. Issues in the trash, which the administrator can't change (Task 2).
6. The import and the demo when Task was renamed or removed (Task 5).

---

### Task 1: Tables and reading

**Files:** `internal/store/migrations/*_issue_types.sql`, `internal/metadata/type.go`, `internal/projects/projects.go`

```go
type Type struct { Entry; Icon int; Default bool }
func ReadTypes(ctx, db, viewer string) ([]Type, error)                        // those the viewer may know
func ProjectTypes(ctx, db, viewer string, projects ...int64) (map[int64][]Type, error)
func LockTypes(ctx, tx, change bool) error
func FindType(all []Type, id, name string) (Type, bool)
```

- [ ] Assert: a database from before has the three types, one scheme, and every project uses it.
- [ ] Assert: an outsider's list and `GET issuetype/{id}` don't have the type.

### Task 2: Operations

**Files:** `internal/issuetypes/types.go`, `schemes.go`, `internal/server/issue_types_test.go`

- [ ] Assert: 401, 403, 404, 409 and 400 of each operation as published.
- [ ] Assert: delete without, with a bad and with a good replacement; history; contexts; screens; trash.
- [ ] Assert: remove from a scheme and assign a scheme are refused while issues are in the way, with their number.
- [ ] Assert: concurrent creates and removals leave no issue with a type that isn't offered.

### Task 3: Issues, fields, workflows

**Files:** `internal/issues/*.go`, `internal/fields/contexts.go`, `screens.go`, `internal/workflows/service.go`, `status.go`

- [ ] Assert: create, edit, `allowedValues`, `defaultIssueTypeId`, history with a new type.
- [ ] Assert: a context and a screen for a new type.

### Task 4: Search

**Files:** `internal/search/resolve.go`, `suggest.go`

- [ ] Assert: by name with spaces, in another case, by ID; an ID wins over a name; a private name gives the same error as a made-up one.

### Task 5: Import and demo

**Files:** `internal/jira/*.go`, `internal/demo/demo.go`

- [ ] Assert: an own type of the same name is kept, others become the fallback with a label.

### Task 6: Web app

**Files:** `web/src/fields/IssueTypesPage.vue`, `web/src/fields/IssueTypeSchemes.vue`, `web/src/projects/ProjectTypes.vue`, `web/src/ui/AppIcon.vue`, `web/mock/issueTypes.ts`, `web/e2e/issue-types.spec.ts`

- [ ] Add, rename, choose an icon, delete with a replacement; schemes; a project's scheme; the default in the form.
- [ ] English dark, German light and Hebrew light at 320 pixels with axe.
