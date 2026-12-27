# Development information

[Design](../../designs/a26-development-info.md)

- [ ] Write internal/server/development_test.go and web/e2e/development.spec.ts.
  Assert hidden issues give 404, senders get no resolution hints, older
  sequences lose and another program cannot read or delete. Check paging.
- [ ] Add the fifteen operations in api/operations.json and GET
  /rest/gidora/1/issue/{issueIdOrKey}/development in api/overlay.json.
  Regenerate. Pass the client ID through internal/auth/{auth,oauth}.go.
  Update oauth_apps.go and oauth_scopes.go for send:gidora-development.
- [ ] Add the development_info.sql migration in internal/store/migrations.
  Implement Routes, submission, retrieval, deletion and summary in
  internal/devinfo/{routes,submit,store,summary}.go. Wire internal/server/server.go
  and classify writes in internal/server/administration_test.go.
- [ ] Add web/src/issues/Development.vue to IssuePage.vue. Update
  web/src/account/{programs.ts,Programs.vue}, all five web/src/locales JSON
  files, web/mock/{development,handlers,server,server.test}.ts.
- [ ] Update docs/{development,known-gaps,compat/decisions}.md and CHANGELOG.md.
  Run formatting, vet, builds, type, locale and UI checks.

## Review Focus

- Equal IDs across programs, kinds, environments and pipelines.
- Concurrent sends, revoked grants, archived projects and former keys.
- Zero characters, giant numbers, misleading URLs, emails and long RTL names.
- Empty and partial pages, stale responses and focus after retry.
