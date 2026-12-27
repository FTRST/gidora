# U3: A large dialog with tabs

Issue: [#292](https://github.com/occupysaas/gidora/issues/292), part of [#43](https://github.com/occupysaas/gidora/issues/43)

- **Track:** U, Interface
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A large dialog for things with a lot of settings, with tabs at the top and the X at the end of the title.
- Another dialog can open inside it. Closing the inner one returns to the same place.
- A click outside never closes a dialog. The X and Escape ask first if something would be lost.

## Out of scope

- Moving pages into dialogs, which is U4.

## Code areas

- `web/src/ui`

## Decisions needed

- What the dialog looks like on a phone.
- Whether an open dialog has an address of its own.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/u3-large-dialog.md`.
3. Work on a branch named `u3-large-dialog`. The pull request says `Closes #292`.
