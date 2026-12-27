# R5 dashboard pages plan

[Design](../../designs/r5-dashboard-pages.md)

- [x] Server tests in internal/server/dashboard_pages_test.go. Assert that a choice
  counts only with access, that each count equals a search for its JQL, that hidden projects and
  filters stay hidden, 400 for bad fields and limits, and that hidden shares survive a rename.
- [x] Migration *_home_dashboards.sql, internal/dashboards/home.go, and
  `replacement` in bulk.go for entries of hidden projects.
- [x] `search.CountValues(ctx, db, user, query, field, limit)` in internal/search/counts.go,
  its handler in internal/filters/counts.go, two modules in internal/dashboards/gadgets.go.
- [x] api/overlay.json: `getHomePage`, `setHomeDashboard`, `deleteHomeDashboard`,
  `countIssuesByField`. Generate the contract and types.
- [x] Mock: web/mock/counts.ts, dashboards.ts, and examples in server.test.ts.
- [x] web/src/dashboards with unit tests: arrange.ts `moves(gadgets, id, stacked)`,
  settings.ts `readConfig(value)` and `writeConfig(module, config)`, queue.ts
  `createQueue(most, pick)`. content.ts reads what a gadget shows.
- [x] DashboardsPage, DashboardPage, DashboardView, GadgetView, GadgetDialog and
  DashboardDialog. Widen ShareDialog, GiveDialog and ChoiceMenu. HomePage and router.ts.
- [x] web/e2e/dashboards.spec.ts, five languages, changelog, known gaps, compat decisions.
- [x] Static checks, and a try by hand on a real server. Leave suites for Actions.

## Review Focus

Settings that are null, a list, or have wrong types; a filter shared but naming hidden
things; deleted fields in columns; a gadget removed or moved in another tab; answers that arrive
after a newer load or after leaving; the first and last place and empty columns when moving; long
names at 320px; labels with quotes; the same component name in two projects; more
values than the limit; losing access to the home dashboard.
