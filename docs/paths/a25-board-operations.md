# A25: Remaining operations for boards

Issue: [#234](https://github.com/occupysaas/gidora/issues/234), part of [#41](https://github.com/occupysaas/gidora/issues/41)

- **Track:** A, REST API
- **Size:** Medium
- **Needs:** [S12](s12-several-boards.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Quick filters on a board, in the app and through the documented operations.
- The remaining documented operations for boards and backlogs: boards of a filter, projects of a board, counts and features.

## Out of scope

- Epics (A6), versions (A8) and stored data (A15).

## Code areas

- `internal/boards`
- `web/src/boards`

## Operations

From the public API descriptions, by operation ID. If one doesn't fit Gidora, leave it
out and say why in `docs/compat/decisions.md`.

`moveIssuesToBacklog`, `getBoardByFilterId`, `getApproximateIssueCountForBacklog`, `getFeaturesForBoard`, `toggleFeatures`, `getApproximateIssueCountForBoard`, `getProjects`, `getProjectsFull`, `getAllQuickFilters`, `getQuickFilter`, `getReportsForBoard`, `getBoardIssuesForSprintJSIS`

## Decisions needed

- Who may define quick filters.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a25-board-operations.md`.
3. Work on a branch named `a25-board-operations`. The pull request says `Closes #234`.
