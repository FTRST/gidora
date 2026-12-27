# R3: Velocity and progress over time

Issue: [#199](https://github.com/occupysaas/gidora/issues/199), part of [#37](https://github.com/occupysaas/gidora/issues/37)

- **Track:** R, Reports and dashboards
- **Size:** Medium
- **Needs:** [R1](r1-report-history.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Velocity: what was planned and finished in the last sprints.
- How many issues were in each status on each day, so that a queue that grows is visible.
- How many issues were created and finished in a period, for a saved filter.

## Out of scope

- Forecasts.

## Code areas

- `internal/boards`, `internal/search`
- `web/src/boards`

## Decisions needed

- How far back a report goes, so that it stays fast with 100,000 issues.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/r3-progress-reports.md`.
3. Work on a branch named `r3-progress-reports`. The pull request says `Closes #199`.
