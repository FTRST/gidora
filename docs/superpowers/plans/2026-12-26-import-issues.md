# Import projects and issues

[Design](../../designs/j2-import-issues.md)

## Tasks

- [ ] Extend `internal/jira/jiratest/site.go`. In `internal/server/jira_import_test.go`
  and `internal/jira/import_test.go` assert API fields, role access, hidden
  partial pages, stable rows after each cancellation, conflicts and deletion.
  Change `cmd/gidora/import_test.go` for the database requirement.
- [ ] Add `internal/store/migrations/NNNN_jira_import.sql` for progress,
  mappings, originals and filtering permissions. Share key checks from
  `internal/projects/projects.go` and workflow locking from
  `internal/workflows/service.go`.
- [ ] Wire `Client.Import(ctx, keys, path, admin, db, out)` in
  `cmd/gidora/{main,import}.go` and `internal/jira/import.go`.
  Share reads in `internal/jira/{check,read,report,database}.go`.
- [ ] Write project, workflow and account transactions in
  `internal/jira/{project,workflow,accounts}.go`. Check administrator,
  site lock, default roles and restricted scheme before publishing.
- [ ] Batch pages in `internal/jira/{page,content}.go`. Share link and rank
  rules in `internal/issues/{richtext,rank}.go`. Document the guarded insert
  in `internal/server/issue_security_sql_test.go`.
- [ ] Update `CHANGELOG.md`, `docs/known-gaps.md`, `docs/compat/decisions.md`.
  Run formatting, vet, builds and web checks. Leave tests for Actions.

## Review Focus

Former keys, open groups, simultaneous imports, cancellation between pages,
missing addresses, duplicate emails, CSV guards, status category collisions,
late statuses, numeric dates, deep documents, restricted comments and gaps.
