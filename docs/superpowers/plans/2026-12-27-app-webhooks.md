# Program webhook implementation plan

[Design](../../designs/h4-app-webhooks.md)

## Review Focus

- An administrator's delegated token, a narrower token, a replacement grant.
- Mixed batches, a zero byte, a changed port and an HTTP loopback callback.
- A private comment, an archive between tries and withdrawal during a POST.
- A failure cursor inside a group of equal milliseconds.

## Tasks

- [ ] Write internal/server/app_webhooks_test.go and web/e2e/app-webhooks.spec.ts.
  Assert 403, isolated pages, partial results, current visibility, cancellation,
  counts, accessible names and width. Classify writes in internal/server/administration_test.go.
- [ ] Add H4 in api/operations.json and webhookCount in api/overlay.json.
  Regenerate the contract and both bindings. Update web/mock/oauth.ts and
  web/mock/server.test.ts for the session-only mock.
- [ ] Add internal/store/migrations/0095_app_webhooks.sql with a grant FK,
  expiry, field IDs and a live view. Reuse the grant ID from A26,
  add RequireProgram in internal/auth/auth.go, check origins and counts in oauth_apps.go, scopes in oauth_scopes.go.
- [ ] Mount AppRoutes in internal/server/server.go. Implement the five operations
  in internal/webhooks/apps.go. Isolate site reads in webhooks.go.
- [ ] Queue single property writes in internal/properties/issues.go and filter
  keys in internal/events/events.go. Match visible fields in internal/issues/history.go. Update internal/webhooks/body.go,
  send.go and deliveries.go for app jobs, final checks and failure retention.
- [ ] Show counts in web/src/account/Programs.vue, label audit columns in
  web/src/people/AuditPage.vue and update web/src/locales/{en,de,fr,pt-BR,he}.json.
  Update docs/oauth.md, docs/known-gaps.md, docs/compat/decisions.md and CHANGELOG.md.
  Run formatting, vet, builds, type and UI checks. Leave tests to Actions.
