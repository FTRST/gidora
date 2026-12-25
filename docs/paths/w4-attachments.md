# W4: Attachments

Issue: [#9](https://github.com/occupysaas/gidora/issues/9)

- **Track:** W, Issues
- **Size:** Medium
- **Needs:** [W1](w1-issue-page.md), [C4](c4-issue-core.md)
- **Notes:** independent, after 0.1.0

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Upload, list, download and delete files on an issue, in the API and on the page.
- Size limits, and safe handling of file names and types.

## Out of scope

- Image editing.

## Code areas

- `internal/attachments`
- `web/src/issues`
- migrations

## Decisions needed

- Where files are stored.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/w4-attachments.md`.
3. Work on a branch named `w4-attachments`. The pull request says `Closes #9`.
