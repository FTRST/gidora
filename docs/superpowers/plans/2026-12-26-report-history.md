# Report history implementation plan

[Design](../../designs/r1-report-history.md)

- [x] `scripts/large/seed.sql`: made-up changes of statuses, estimates and sprints that end in what each
  issue is now. Measure the query as three people before settling on the history.
- [x] The migration `*_report_history.sql`: `status_categories (status_id, since, category)`, filled with
  today's categories since `-infinity`, two triggers on `statuses`, and the index `issue_changes_sprint`.
- [x] `internal/store/report_history_test.go`: old and new statuses, a changed category, a
  renamed status without a new row, a deleted status that keeps its rows.
- [x] `internal/server/report_history_test.go`: the cases in the design, each as one line for each issue.
- [x] `internal/reports/past.go`: `Read(ctx, db, viewer, project, sprint, moments, each) error`, `State`,
  `Status` and `TimedOut`.
- [x] `internal/reports/days.go`: `Days(first, last, timeZone string, now time.Time) ([]time.Time, error)`.
  `internal/notifications/when.go`: `Zone(name)`, which the settings use too. `internal/reports/days_test.go`.
- [x] `scripts/large/reports.go`: the command `reports` prints times and has no limits. No test
  measures time.
- [x] The same cases by hand on a real server, and the times with 100,000 issues.
- [x] `CHANGELOG.md`, `docs/known-gaps.md`, `docs/compat/decisions.md`. The allowed Go checks.

## Review Focus

- Any way to learn of an issue, a sprint or a project that the viewer can't see, also by its ID.
- A change at exactly the moment, and the moment when a sprint was completed.
- An issue in several closed sprints, and one that a sprint finished and another took later.
- A sprint, status or field that was deleted, and custom fields named like built-in ones.
- One save with several changes, and several changes of one issue between two moments.
- The sixth report in a row on one connection.
- An imported issue that changed for the first time after the import.
- Midnight that doesn't exist, a day that isn't over, and ranges that are too long.
