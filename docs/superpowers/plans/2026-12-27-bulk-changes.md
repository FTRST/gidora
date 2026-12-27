# Bulk changes

See [A14](../../designs/a14-bulk-changes.md).

- [ ] Add internal/server/bulk_test.go and web/e2e/bulk.spec.ts. Assert
  mixed success, anonymous failures, 409, owner-only cancel and keyboard review.
- [ ] Add platform operations in api/operations.json and recent jobs in
  api/overlay.json. Regenerate. Cover each in web/mock/server.test.ts.
- [ ] Add bulk_jobs and items in internal/store/migrations. Register BulkRoutes
  in internal/server/server.go. In internal/issues/bulk.go and bulk_worker.go
  implement submission, owner reads and one BulkStep per transaction.
  Start RunBulk in cmd/gidora/main.go.
- [ ] Share changes in internal/issues/issues.go and watchers.go. Suppress
  events in internal/events/events.go. Collect recipients in
  internal/notifications/notifications.go and link mail in email.go.
- [ ] Wire web/mock/bulk.ts through handlers.ts and data.ts. Add BulkDialog.vue,
  BulkPage.vue and selection to Results.vue in web/src/search. Register in
  web/src/router.ts and translate web/src/locales/{en,de,fr,pt-BR,he}.json.
- [ ] Update docs/compat/decisions.md, docs/known-gaps.md and CHANGELOG.md.
  Review all changes and run formatting, vet, builds and web checks.

## Review Focus

Repeated IDs and former keys, hidden failures, deactivation between steps,
invalid transitions, zero characters, retry after rollback, cancel at the
last issue, stale search tokens and long translated labels.
