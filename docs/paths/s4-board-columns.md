# S4: Board columns

Issue: [#71](https://github.com/occupysaas/gidora/issues/71), part of [#33](https://github.com/occupysaas/gidora/issues/33)

- **Track:** S, Statuses and workflows
- **Size:** Medium
- **Needs:** [S2](s2-workflows.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Administrators of a project choose the board's columns and which statuses each one holds.
- Statuses without a column are pointed out, so that no issue goes missing.
- Dropping a card in a column with several statuses asks which one, or picks the only one allowed.

## Out of scope

- Limits on cards per column.
- Several boards for one project.

## Code areas

- `internal/boards`, `web/src/boards`
- migrations

## Decisions needed

- What the backlog means when there are several To Do statuses.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/s4-board-columns.md`, and get the maintainer's
   agreement before building.
3. Work on a branch named `s4-board-columns`. The pull request says `Closes #71`.
