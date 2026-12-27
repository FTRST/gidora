# Field Contexts Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Fields have different choices and defaults for some projects and issue types, and can be limited to them.

**Architecture:** Contexts are rows. A SQL function finds the one for a field, project and type. One Go helper puts "does the field exist for this issue" into every query that reads values.

**Tech Stack:** Go, pgx, PostgreSQL 18, Vue 3.5, TypeScript, Playwright.

**Spec:** `docs/designs/f8-field-contexts.md`

## Global Constraints

- Never run test suites locally.
- Existing fields, contexts and choices keep their IDs.
- A project's own context wins, also when it leaves out the issue type.
- What someone can't see answers exactly like something that doesn't exist.
- No query per issue or per project.
- Locks: projects, screen revision, field, as issue saves do.

## Review Focus

1. A context whose only project is in the trash or gone for good must not apply everywhere (Tasks 1 and 2).
2. A choice named "10001", and the same name in several contexts, one of them private (Task 4).
3. An empty value, a negative and a sort over a hidden value (Task 4).
4. The issue type and the field change in one request (Task 3).
5. A default with a disabled or deleted choice, with a required field, and an explicit `null` (Task 3).
6. A person known only through a field that no longer exists for the issue loses that permission (Task 1).
7. Deleting a context while issues, issues in deleted projects or workflow actions use its choices (Task 2).

---

### Task 1: Tables and the rule

**Files:** `internal/store/migrations/*_field_contexts.sql`, `internal/fields/where.go`

```sql
field_context(field bigint, project bigint, type integer) RETURNS SETOF bigint -- no type means any
visible_contexts(viewer text) RETURNS SETOF bigint
```
```go
func Exists(field, issue string) string // SQL: the field exists for the issue
func VisibleOption(viewer string) string
func ReadUses(ctx, db, viewer string, projects, fields []int64) (Uses, error)
func (u Uses) Of(project int64, kind int) map[int64]Use // by field
```

- [ ] Each field gets a context with its own ID, and each choice belongs to it.
- [ ] `issue_permissions` ignores people in fields that don't exist for the issue.

### Task 2: Operations

**Files:** `internal/fields/contexts.go`, `options.go`, `fields.go`, `internal/server/field_contexts_test.go`

Every change reads the contexts under the locks, edits one in memory, and calls one `save`.

- [ ] Assert: 400 for a project in two contexts, two general ones, repeated IDs and names; 404 for unknown projects, also those someone can't see; 403 for others.
- [ ] Assert: removing the last project makes it general, or fails if there is one already.
- [ ] Assert: mappings, defaults and options of each context, and paging.

### Task 3: Issues

**Files:** `internal/issues/custom.go`, `screens.go`, `transitions.go`, `estimates.go`, `issues.go`, `internal/boards/estimates.go`

- [ ] Assert: two projects have different `allowedValues`; a limited field is in neither form and refused.
- [ ] Assert: an old choice stays while the summary changes, can be sent again and cleared, but not chosen by another issue.
- [ ] Assert: a type change hides the value, changing back shows it.
- [ ] Assert: defaults as in the spec, and an action with a choice of another project does nothing.

### Task 4: Search

**Files:** `internal/search/custom.go`, `resolve.go`, `suggest.go`

- [ ] Assert: a name finds both contexts, an ID one, EMPTY includes hidden values.
- [ ] Assert: a private name gives an outsider the same error as a made-up one, and no suggestion.

### Task 5: Import

**Files:** `internal/jira/fields.go`, `import_test.go`

- [ ] Assert: a limited field with the same name isn't used, and values come over.

### Task 6: Web app

**Files:** `web/src/fields/SettingsPage.vue`, `ChoicesPage.vue`, `FieldsPage.vue`, `fields.ts`, `web/src/issues/customFields.ts`, `CustomFields.vue`, `web/src/workflows/ActionEditor.vue`, `web/mock/contexts.ts`, `web/mock/fields.ts`, `web/e2e/field-contexts.spec.ts`

- [ ] Two projects show different choices, defaults are filled in, an old value stays.
- [ ] English dark, German light and Hebrew light at 320 pixels with axe.
