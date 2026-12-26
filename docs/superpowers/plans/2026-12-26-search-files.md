# Search for issues with files

[Design](../../designs/w7-search-files.md)

## Tasks

- [ ] In `internal/server/search_files_test.go`, compare issue IDs and counts
  before and after deletion. Check unfinished uploads, a hidden issue,
  a nonmember and 400 responses for invalid operators and sorting.
- [ ] In `internal/jql/parse.go`, allow only Is and IsNot for attachments.
  In `internal/search/sql.go`, have builder.builtin return EXISTS or NOT EXISTS
  for completed rows on i.id.
- [ ] In `web/e2e/search-files.spec.ts`, check both choices, clearing, sort,
  reload, width and accessibility. In `web/mock/server.test.ts`, check the demo
  files and rejected operators. In `web/mock/jql.ts`, parse the same clauses
  and match issue.files.
- [ ] In `web/src/search/query.ts`, round-trip the keyword operand through
  controls and query. Add the selector in `web/src/search/SimpleSearch.vue`
  and both labels in `web/src/locales/{en,de,fr,pt-BR,he}.json`.
- [ ] Update `docs/compat/decisions.md`, `docs/known-gaps.md` and
  `CHANGELOG.md`. Run formatting, vet, builds and web checks. Tests run in CI.

## Review Focus

- Two files on one issue, a zero-byte file and an upload still in progress.
- NOT and OR around conditions on issues hidden by membership or level.
- Singular field name, equality with EMPTY, quoted EMPTY and ORDER BY.
- A project filter and existing sort when the file choice changes.
