# U4: Create and edit in dialogs everywhere

Issue: [#293](https://github.com/occupysaas/gidora/issues/293), part of [#43](https://github.com/occupysaas/gidora/issues/43)

- **Track:** U, Interface
- **Size:** Large
- **Needs:** [U2](u2-search-to-choose.md), [U3](u3-large-dialog.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A button creates, and opens a dialog. Editing opens one too.
- Create, Save and Cancel are at the bottom of the dialog.
- Pages for settings follow the same rule, such as email, sign-in, groups, columns and estimates.

## Out of scope

- Editing one field in place on an issue, signing in, and the filters of a list.

## Code areas

- `web/src`

## Decisions needed

- Which pages stay pages, such as the workflow editor, and why.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/u4-edit-in-dialogs.md`.
3. Work on a branch named `u4-edit-in-dialogs`. The pull request says `Closes #293`.
