# Jira import page implementation plan

[Design](../../designs/j5-import-page.md)

## Tasks

- [x] Add internal/server/jira_page_test.go and internal/jira/codes_test.go.
  Assert session rights, no token in answers or any table, one owner across
  servers, pause after shutdown and lock loss, resume, discard and mapped labels.
- [x] Add web/src/people/jira.test.ts and web/e2e/jira.spec.ts. Assert selection,
  matches, progress intervals, totals, width and axe at each step.
- [x] Add JiraAction and JiraRun to api/overlay.json. Generate api/openapi.json,
  internal/api/types.gen.go and web/src/api/schema.d.ts. Cover both operations
  in web/mock/jira.ts, web/mock/handlers.ts, web/mock/server.ts and web/mock/server.test.ts.
- [x] Add internal/jira/codes.go. Adapt report.go, check.go, client.go, database.go,
  files.go, workflow.go, project.go and import.go there for coded notes, check
  progress and reports. Preserve command output.
- [x] Add internal/store/migrations/*_jira_run.sql and internal/jira/run.go.
  Wire GET state and POST list, check, match, start, stop, resume and discard
  through internal/server/server.go and cmd/gidora/main.go. Add the browser
  server in internal/jira/jiratest/browser/main.go.
- [x] Add web/src/people/JiraImport.vue and jira.ts. Link from PeoplePage.vue
  and web/src/router.ts. Allow labels with bdi in web/src/ui/CheckBox.vue. Translate in web/src/locales/{en,de,fr,pt-BR,he}.json.
- [x] Update docs/paths/j5-import-page.md, docs/compat/decisions.md,
  docs/known-gaps.md and CHANGELOG.md. Run formatting, vet, builds, type and
  UI checks. Leave suites for CI.

## Review Focus

- Former keys, duplicates, hostile hosts, redirects and a token in a failed request.
- An old tab, a demoted starter, a stop from another process and a dead owner.
- A restart after one committed page, number gaps and skipped files.
- A hidden address, a prior mapping, long mixed-direction names and a zero estimate.
