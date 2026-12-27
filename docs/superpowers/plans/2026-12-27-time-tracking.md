# A9 implementation plan

1. Write internal/server/worklogs_test.go and web/e2e/worklogs.spec.ts.
   Assert hidden IDs give 404, sums exclude them and edits adjust once.
2. Update api/operations.json and regenerate. Add worklogs and issue
   estimates in internal/store/migrations, grants in internal/access/access.go.
3. Add WorklogRoutes in internal/issues/worklogs.go and register in
   internal/server/server.go. Reuse writable and VisibleComment. Connect
   timetracking to issues.go, fields.go, screens.go and history.go.
4. Extend internal/jql/reference.go, parse.go and internal/search/sql.go,
   resolve.go and suggest.go. Check filters and ordering as two readers.
5. Add web/src/issues/Worklogs.vue and duration inputs, five locales,
   web/mock/handlers.ts and web/mock/server.test.ts. Check keyboard CRUD
   and localized dialogs. Run formatting, vet, type checks and builds.

## Review Focus

Former keys, removed groups, edits without visibility, null, zero bytes,
overflow, concurrent adjustments, page boundaries and stale totals.
