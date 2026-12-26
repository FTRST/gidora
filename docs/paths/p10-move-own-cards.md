# P10: Move your own cards on the board

Issue: [#142](https://github.com/occupysaas/gidora/issues/142), left open by [#34](https://github.com/occupysaas/gidora/issues/34)

- **Track:** P, Projects and people
- **Size:** Small
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- People who may only move issues that they report or are assigned can do so on the board, not only on the issue page.
- Other cards don't look movable to them.

## Out of scope

- Changing the permission rules.

## Code areas

- `internal/boards`
- `web/src/boards`

## Decisions needed

- How the board learns this for many cards at once.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/p10-move-own-cards.md`.
3. Work on a branch named `p10-move-own-cards`. The pull request says `Closes #142`.
