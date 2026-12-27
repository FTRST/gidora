# R2: Sprint reports

Issue: [#198](https://github.com/occupysaas/gidora/issues/198), part of [#37](https://github.com/occupysaas/gidora/issues/37)

- **Track:** R, Reports and dashboards
- **Size:** Large
- **Needs:** [R1](r1-report-history.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A burndown of the active sprint and of closed ones, by estimates or by number of issues.
- For a closed sprint: what was finished, what wasn't, and what was added or removed after it began.
- Every chart is also a table, works by keyboard and doesn't rely on color.

## Out of scope

- Reports over several projects.

## Code areas

- `internal/boards`
- `web/src/boards`

## Decisions needed

- Which days count, and whose time zone a day belongs to.
- Whether a chart needs a library. Prefer none.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/r2-sprint-reports.md`.
3. Work on a branch named `r2-sprint-reports`. The pull request says `Closes #198`.
