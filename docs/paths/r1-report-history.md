# R1: What issues were like on a day

Issue: [#197](https://github.com/occupysaas/gidora/issues/197), part of [#37](https://github.com/occupysaas/gidora/issues/37)

- **Track:** R, Reports and dashboards
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Work out from the history which status, sprint and estimate each issue had at a given time. All reports use this one place.
- Issues that someone can't see never count, and a report never shows that they exist.
- Issues that were deleted or came with an import are covered: say what a report can know about them.

## Out of scope

- Pages for reports (R2, R3).

## Code areas

- `internal/issues`, `internal/boards`
- migrations

## Decisions needed

- Whether to work it out from the history each time or to save a state each day.
- How a report says that hidden issues may be missing, if it says so at all.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/r1-report-history.md`.
3. Work on a branch named `r1-report-history`. The pull request says `Closes #197`.
