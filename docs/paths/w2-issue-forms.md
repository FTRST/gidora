# W2: Create and edit forms

Issue: [#7](https://github.com/occupysaas/gidora/issues/7)

- **Track:** W, Issues
- **Size:** Medium
- **Needs:** [W1](w1-issue-page.md), [C4](c4-issue-core.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Create and edit dialogs, using the shared form row.
- A rich text editor for the description.
- Errors shown beside the field they belong to, and a warning before unsaved changes are lost.

## Out of scope

- Custom fields.
- Attachments (W4).

## Code areas

- `web/src/issues`

## Decisions needed

- Which editor library to use. Check its licence, including any paid parts.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/w2-issue-forms.md`.
3. Work on a branch named `w2-issue-forms`. The pull request says `Closes #7`.
