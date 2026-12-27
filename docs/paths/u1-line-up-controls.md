# U1: Line up fields, lists and buttons

Issue: [#290](https://github.com/occupysaas/gidora/issues/290), part of [#43](https://github.com/occupysaas/gidora/issues/43)

- **Track:** U, Interface
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Text boxes, drop-downs and buttons in one row line up, also when only some of them have a label above, a hint or an error below.
- The same height for all controls in a row, at every width and in every language.
- A check in the browser tests that finds rows out of line.

## Out of scope

- A new design.

## Code areas

- `web/src/ui`
- `web/e2e`

## Decisions needed

- Whether FormRow alone solves it, or the pages need changes too.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/u1-line-up-controls.md`.
3. Work on a branch named `u1-line-up-controls`. The pull request says `Closes #290`.
