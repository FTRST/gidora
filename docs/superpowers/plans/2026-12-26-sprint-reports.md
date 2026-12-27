# Sprint reports implementation plan

[Design](../../designs/r2-sprint-reports.md)

- [x] The migration `*_sprint_started.sql`: `sprints.started_at timestamptz`, empty for all present sprints.
- [x] `api/overlay.json`: `getSprintReport`, `GET /rest/gidora/1/sprint/{sprintId}/report?timeZone=`, with
  `SprintReport`, `SprintReportDay`, `SprintWork`, `SprintTotals` and `SprintReportIssue`.
- [x] `internal/server/sprint_report_test.go`: the cases in the design. Times are set with SQL, so that a
  sprint has several days. No test measures time.
- [x] `internal/reports/past.go`: `InTime(ctx, db, func(pgx.Tx) error) error`, which `Read` uses too.
  `internal/reports/days.go`: `MaxDays`.
- [x] `internal/boards/sprints.go` sets `started_at`. `internal/boards/report.go` answers.
- [x] `web/src/ui/scale.ts` with `scale(values)`, and `web/src/boards/burndown.ts` with `burndown(report, by)`. Each with
  unit tests.
- [x] `web/src/ui/SeriesChart.vue`, also with bars on the page `/components`.
- [x] `web/src/boards/SprintReportPage.vue` and `ReportIssues.vue`, the route, and the links in
  `SprintHeader.vue`, `BoardPage.vue` and `ClosedSprintsPage.vue`.
- [x] All five languages, the mock server, `web/e2e/sprint-report.spec.ts`.
- [x] `CHANGELOG.md`, `docs/known-gaps.md`, `docs/compat/decisions.md`. The allowed checks, and a try by hand.

## Review Focus

- Any number, name or note that tells of an issue that the reader can't see.
- Issues finished before the sprint began, added and removed again, moved to the next sprint, and in two closed sprints.
- Midnight at the start or the end, days on which clocks change, and a sprint that lasts minutes.
- A start date after the completion, no dates at all, and a planned end far away or before the start.
- Estimates that are negative, tiny, huge or missing, and sums such as 0.1 + 0.2.
- A sprint completed or deleted while its report is read.
- 400 days or 1,600 issues at a width of 320 pixels.
