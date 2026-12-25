# B2: Drag and drop with status changes

Issue: [#11](https://github.com/occupysaas/gidora/issues/11)

- **Track:** B, Boards
- **Size:** Medium
- **Needs:** [B1](b1-board.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Move cards between columns and reorder them within one.
- Status changes through the documented transition endpoints.
- The same moves by keyboard, announced to screen readers.
- If a move fails, the card goes back and the reason is shown.

## Out of scope

- A workflow editor.

## Code areas

- `internal/workflow`, `internal/boards`
- `web/src/boards`

## Decisions needed

- The default workflow.
- How order is stored so that two people can move cards at once.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/b2-drag-drop.md`.
3. Work on a branch named `b2-drag-drop`. The pull request says `Closes #11`.
