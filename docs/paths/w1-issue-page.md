# W1: Issue page

Issue: [#6](https://github.com/occupysaas/gidora/issues/6)

- **Track:** W, Issues
- **Size:** Medium
- **Needs:** [C5](c5-app-shell.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A page that shows an issue's fields, description and people, and can be linked to.
- Editing a single field in place.
- A rich text view with a placeholder for content it doesn't know. See
  [C4's design](../designs/c4-issue-core.md).
- Loading, empty, not-found and error states.
- Built on mock data, then connected to the real server when C4 has merged.

## Out of scope

- The create form (W2).
- Comments (W3).

## Code areas

- `web/src/issues`

## Decisions needed

- Which fields show first on a phone.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/w1-issue-page.md`.
3. Work on a branch named `w1-issue-page`. The pull request says `Closes #6`.
