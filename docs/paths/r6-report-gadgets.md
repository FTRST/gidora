# R6: Reports on dashboards

Issue: [#203](https://github.com/occupysaas/gidora/issues/203), part of [#37](https://github.com/occupysaas/gidora/issues/37)

- **Track:** R, Reports and dashboards
- **Size:** Medium
- **Needs:** [R2](r2-sprint-reports.md), [R3](r3-progress-reports.md), [R5](r5-dashboard-pages.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- The sprint reports and the progress reports as gadgets, with a board or filter to choose.
- A gadget that can't show anything says why, without naming what is hidden.

## Out of scope

- New kinds of reports.

## Code areas

- `web/src/dashboards`, `web/src/boards`

## Decisions needed

- How often an open dashboard asks for new data.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/r6-report-gadgets.md`.
3. Work on a branch named `r6-report-gadgets`. The pull request says `Closes #203`.
