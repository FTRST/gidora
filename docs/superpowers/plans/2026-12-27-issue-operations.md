# Issue operations implementation plan

[Design](../../designs/a24-issue-operations.md)

- [x] Add internal/server/issue_operations_test.go for visible and private IDs,
  archive errors, project mappings, validation rollback and stored versions.
- [x] Extend api/operations.json and regenerate. Classify routes in
  internal/auth/oauth_scopes.go and internal/server/administration_test.go.
- [x] Share comment and history readers in internal/comments/comments.go and
  internal/issues/history.go. Add bulk requests in internal/issues/changelogs.go.
  Assert field filtering happens before paging.
- [x] Add internal/attachments/archive.go. Read the directory with file.Seek
  and file.Read. Refuse invalid offsets, large counts and oversized names.
- [x] Add internal/search/operations.go and sanitize.go. Reuse the search compiler for match
  and picker. Verify recipient lookup cannot disclose hidden project names.
- [x] Add internal/workflows/operations.go and history.go. Use catalog.save,
  snapshot_workflow in internal/store/migrations/*_workflow_history.sql
  and internal/jira/workflow.go. Check type overrides and unchanged versions.
- [x] Wire web/mock/issueOperations.ts into handlers.ts and server.test.ts.
  Update CHANGELOG.md, docs/known-gaps.md and docs/compat/decisions.md.
  Run formatting, vet, builds, type, locale and UI checks. Leave suites to CI.

## Review Focus

- Missing, duplicate, archived and restricted IDs, former keys and private links.
- Truncated ZIPs, forged counts, oversized directories and object storage ranges.
- Numeric names, quoted JQL, invisible recipients and zero characters.
- Concurrent publication, rejected copies, stale versions and private projects.
