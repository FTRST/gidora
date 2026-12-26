# W6: Files while creating an issue

Issue: [#158](https://github.com/occupysaas/gidora/issues/158), left open by [#9](https://github.com/occupysaas/gidora/issues/9)

- **Track:** W, Issues
- **Size:** Small
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Choose files in the dialog that creates an issue. If one fails, the issue still exists and the dialog says which file is missing.

## Out of scope

- Files in comments.

## Code areas

- `web/src/issues`

## Decisions needed

- Whether files are uploaded before or after the issue is created.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/w6-files-on-create.md`.
3. Work on a branch named `w6-files-on-create`. The pull request says `Closes #158`.
