# Jira check implementation plan

[Design](../../designs/j1-jira-check.md)

- [ ] Start with internal/jira/check_test.go, cmd/gidora/import_test.go and
  internal/server/jira_test.go. Assert exact counts across pages, protected
  CSV edits, safe errors, command refusal and former key visibility.
- [ ] Build internal/jira/jiratest/site.go as an http.Handler and
  internal/jira/client.go and read.go. New returns a Client. Issues calls
  back per page. Verify the two allowed POSTs, incomplete comments only,
  token progress, retries, cancellation and refusal of redirects.
- [ ] In internal/issues/richtext.go and internal/fields/fields.go share
  document inspection and custom kind lookup. In internal/jira/check.go,
  report.go and people.go implement Client.Check with project keys, CSV
  path, optional database and output writer. Count unsafe links and skipped
  comments separately. Never keep more than five examples.
- [ ] In internal/store/store.go and internal/jira/database.go check migration
  names and compare keys, statuses and addresses. Verify stale schemas stay stale.
- [ ] Wire cmd/gidora/main.go and import.go. Update CHANGELOG.md,
  docs/known-gaps.md and docs/compat/decisions.md. Format, vet, build and
  run the web checks. Leave test execution to CI.

## Review Focus

- Host lookalikes, redirects, unexpected paths, response bodies in errors.
- Repeated tokens, partial comments, long histories, a gap in issue numbers.
- Hidden email, role-only users, formula prefixes and damaged CSV files.
- Former keys, missing migrations and statuses with numeric names.
