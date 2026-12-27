# Progress reports implementation plan

[Design](../../designs/r3-progress-reports.md)

- [x] `api/overlay.json`: `getVelocity` (`GET /rest/gidora/1/project/{projectIdOrKey}/velocity`),
  `getStatusHistory` (`…/status-history?from=&to=&timeZone=`) and `getFilterProgress`
  (`GET /rest/gidora/1/filter/{id}/progress?from=&to=&timeZone=`), with `Velocity`, `VelocitySprint`,
  `StatusHistory`, `CategoryCounts`, `StatusCounts`, `FilterProgress` and `FilterProgressDay`.
- [x] `internal/server/progress_reports_test.go`: the cases in the design. Days pass with SQL. No test measures time.
- [x] `internal/reports`: `Read(ctx, db, viewer, project, sprints []int64, moments, each)`,
  `ReadFilter(ctx, db, viewer, query, moments, each)` and `Period(first, last, timeZone, now)`, which returns the start
  and then the end of each day. `Days` stays for R2.
- [x] `internal/boards/progress.go`: `velocity` and `statusHistory`. `began` in `report.go` says when a sprint began,
  for both reports. `internal/filters/progress.go`: `progress`.
- [x] `web/mock/reports.ts`: the same three. `web/src/boards/progress.ts` with unit tests: `period`, `weeks`, `velocity`.
- [x] `web/src/ui/SeriesChart.vue`: the look `middle`.
- [x] `VelocityReport.vue`, `StatusReport.vue`, `FilterReport.vue`, `ReportsPage.vue`, `FilterReportPage.vue`, routes and links.
- [x] All five languages, `web/e2e/progress-reports.spec.ts`.
- [x] `scripts/large reports`: several sprints and filters. By hand only.
- [x] `CHANGELOG.md`, `docs/known-gaps.md`, `docs/compat/decisions.md`. The allowed checks, and a try by hand.

## Review Focus

- Any number, status or message that tells of an issue, a project or a name that the reader can't see.
- A sprint whose numbers differ from its own report: finished before the start, added, removed, moved on, in two sprints.
- Two sprints at once, one inside the other, and ten that ended at the same moment (imports).
- Midnight, days on which clocks change, today, and a period that begins before the project or in the future.
- A status that is renamed, deleted or replaced, and two statuses with the same name.
- A filter without a query, with `ORDER BY`, `currentUser()`, `membersOf()`, and with OR at its top.
- Long names of sprints and statuses at 320 pixels and in Hebrew.
- A second choice while the first report still loads.
