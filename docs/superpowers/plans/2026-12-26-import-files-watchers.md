# Import files and watchers

[Design](../../designs/j4-import-files-watchers.md)

## Review Focus

- Redirect chains, signed URLs in errors, private IPv4 and IPv6 destinations.
- Zero bytes, an exact piece boundary, wrong lengths and cancellation after a piece.
- Repeated IDs, a removed file, concurrent ordinary uploads and a lost restriction.
- Hidden watchers, duplicate matches and an inactive account.

## Tasks

- [x] Extend internal/jira/jiratest/site.go and internal/jira/{check_test,import_test,files_test}.go.
  Compare pieces, watches and mappings after each stop. Check skipped files,
  redirects and retries. In internal/server/{jira_import_test,jira_files_test}.go
  assert member reads, outsider 404s, history IDs and no automatic watches.
- [x] Share fileLimit in cmd/gidora/import.go. Extend internal/jira/{client,read,report,check}.go
  for metadata, preview counts and the watcher path. Keep JSON redirects off.
- [x] Share staging and piece writes in internal/attachments/attachments.go.
  In internal/jira/{files,watchers,import}.go run the second pass between
  readPages and finish. Commit each mapping with its records.
- [x] Preserve attachment changes in internal/jira/content.go and resolve IDs in internal/jira/project.go
  before publication. Update CHANGELOG.md, docs/known-gaps.md and
  docs/compat/decisions.md. Review the diff and run formatting, vet, builds,
  type and interface checks. Leave suites to CI.
