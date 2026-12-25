# W3: Comments and activity

Issue: [#8](https://github.com/occupysaas/gidora/issues/8)

- **Track:** W, Issues
- **Size:** Medium
- **Needs:** [W2](w2-issue-forms.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Add, edit, delete and list comments, in the API and on the issue page.
- A history of field changes on the issue page.

## Out of scope

- Mentions and notifications.

## Code areas

- `internal/comments`
- `web/src/issues`
- migrations

## Decisions needed

- Which changes the history records.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/w3-comments-activity.md`.
3. Work on a branch named `w3-comments-activity`. The pull request says `Closes #8`.
