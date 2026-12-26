# Import fields and sprints

**Goal** Preserve searchable values and sprint membership through retries.
[Design](../../designs/j3-import-fields-sprints.md)

## Tasks

- [ ] Extend internal/jira/jiratest/site.go, check_test.go and import_test.go
  with choice aliases, exact amounts and competing sprints. Compare definitions,
  options, values and both memberships after interrupting every request.
  In internal/server/jira_import_test.go check field reads, JQL, history,
  board results and hidden issues.
- [ ] In internal/jira/check.go, report.go and import.go share field definitions
  and board reads. In fields.go map values in savePage (page.go) and changes
  in content.go. Reuse field creation in internal/fields/fields.go and decimal
  validation in internal/issues/custom.go.
- [ ] In internal/jira/sprints.go saveSprints(ctx, tx) reads saved originals
  at finish in project.go. Assert one active sprint and closed snapshots.
- [ ] Update CHANGELOG.md, docs/known-gaps.md, docs/compat/decisions.md and
  docs/designs/jira-import.md. Run formatting, vet, builds and web checks.

## Review Focus

- Duplicate or trashed fields, empty lists, long Unicode values and lost precision.
- Disabled choices, inactive people and changes without current values.
- Repeated board results, missing dates and sprints first seen after a restart.
- Restricted issues in search and board results. Global names and choices.
