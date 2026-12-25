# B1: Board

Issue: [#10](https://github.com/occupysaas/gidora/issues/10)

- **Track:** B, Boards
- **Size:** Medium
- **Needs:** [C4](c4-issue-core.md), [C5](c5-app-shell.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Board and column endpoints from the Jira Software API description.
- A board page with a column per status and a card per issue, usable on a phone.

## Out of scope

- Moving cards (B2).

## Code areas

- `internal/boards`
- `web/src/boards`
- migrations

## Decisions needed

- How columns map to statuses.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/b1-board.md`.
3. Work on a branch named `b1-board`. The pull request says `Closes #10`.
