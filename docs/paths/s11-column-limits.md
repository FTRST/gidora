# S11: Limits for board columns

Issue: [#138](https://github.com/occupysaas/gidora/issues/138), left open by [#33](https://github.com/occupysaas/gidora/issues/33)

- **Track:** S, Statuses and workflows
- **Size:** Small
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Project administrators can set the least and most issues for a column.
- The board shows when a column is outside its limits, not by color alone. Nothing is blocked.

## Out of scope

- Several boards (S12).

## Code areas

- `internal/boards`, `internal/projects`
- `web/src/boards`

## Decisions needed

- Whether hidden issues count, since a count can reveal them.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/s11-column-limits.md`.
3. Work on a branch named `s11-column-limits`. The pull request says `Closes #138`.
