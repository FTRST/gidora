# Administration log implementation plan

[Design](../../designs/a22-administration-log.md)

1. Add internal/server/administration_test.go and web/e2e/administration.spec.ts.
   Check write coverage, privacy, rollback, secret exclusion and dismissal.
2. Extend api/operations.json, api/extract.mjs and api/overlay.json with
   audit, configuration, banner, announcement and retention. Regenerate.
3. Add internal/store/migrations/*_administration.sql and internal/audit/audit.go.
   Call Record(ctx, tx, account, origin) at the transaction boundaries in
   the design table. Run expiry from cmd/gidora/main.go.
4. Add internal/server/administration.go and register in server.go.
   Assert 403, 400, newest first, filters and immutable snapshots.
5. Update web/mock/{handlers,data,server.test}.ts, web/src/router.ts,
   App.vue, people/{PeoplePage,AuditPage,ServerSettings,Announcement}.vue
   and locales/{en,de,fr,pt-BR,he}.json. Check widths and accessibility.
6. Update CHANGELOG.md, docs/known-gaps.md and docs/compat/decisions.md.
   Run formatting, vet, builds and web checks. Leave suites to CI.

## Review Focus

- Failed transactions, pooled connection reuse, provider and CLI writes
- Deleted projects, stale administrator privileges and hidden settings
- URL credentials, query strings, email in names and opaque rule bodies
- Empty pages, equal timestamps, reversed dates, zero bytes and 501 characters
- Changed audience, sign-out, long Hebrew text and unsaved settings
