# R4 dashboard implementation plan

[Design](../../designs/r4-dashboards.md)

- [x] Add internal/server/dashboards_test.go and web/mock/server.test.ts
  examples. Assert 404 for hidden data, 403 for readers writing, private
  copies, row shifts, stars and atomic transfer.
- [x] Register operations in api/operations.json and api/overlay.json.
  Normalize position in api/extract.mjs. Generate api/openapi.json,
  internal/api/types.gen.go and web/src/api/schema.d.ts.
- [x] Add internal/store/migrations/*_dashboards.sql and visible_dashboards(viewer).
  Share validation and presentation with internal/filters/shares.go.
- [x] Wire dashboards.Routes in internal/server/server.go. Implement save,
  read, search, star and bulk in internal/dashboards/{dashboards,list,bulk}.go.
  Add locked layout and item operations in gadgets.go and properties.go.
- [x] Add web/mock/dashboards.ts and wire data.ts, filters.ts and handlers.ts.
  Update docs/compat/decisions.md, docs/known-gaps.md and CHANGELOG.md.
  Format, vet, type check and build. Leave suites for Actions.

## Review Focus

Hidden IDs mixed with owned ones, private data in administrator searches,
inactive owners, trashed projects, role echoes, crossed dashboard and item
IDs, simultaneous moves, duplicate names, oversized JSON and unknown modules.
