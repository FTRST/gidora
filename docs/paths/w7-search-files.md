# W7: Search for issues with files

Issue: [#159](https://github.com/occupysaas/gidora/issues/159), left open by [#9](https://github.com/occupysaas/gidora/issues/9)

- **Track:** W, Issues
- **Size:** Small
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- `attachments is not EMPTY` and `attachments is EMPTY` in JQL.

## Out of scope

- Searching inside files.

## Code areas

- `internal/jql`, `internal/search`

## Decisions needed

- Whether the simple search controls offer it too.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/w7-search-files.md`.
3. Work on a branch named `w7-search-files`. The pull request says `Closes #159`.
