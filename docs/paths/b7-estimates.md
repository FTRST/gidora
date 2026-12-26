# B7: Estimates

Issue: [#163](https://github.com/occupysaas/gidora/issues/163), left open by [#13](https://github.com/occupysaas/gidora/issues/13)

- **Track:** B, Boards
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Give an issue an estimate in points. The backlog and the board show the sum for each sprint and column.
- The documented operations for a board's estimation.

## Out of scope

- Tracking time.
- Reports that use estimates (#37).

## Code areas

- `internal/boards`, `internal/fields`
- `web/src/boards`, `web/src/issues`

## Decisions needed

- Whether the estimate is a custom field or a field of its own.
- How sums treat issues that someone can't see.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/b7-estimates.md`.
3. Work on a branch named `b7-estimates`. The pull request says `Closes #163`.
