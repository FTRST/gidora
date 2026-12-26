# F9: Choose the columns of search results

Issue: [#148](https://github.com/occupysaas/gidora/issues/148), left open by [#35](https://github.com/occupysaas/gidora/issues/35)

- **Track:** F, Custom fields and screens
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- People choose which fields the results show and in what order, and a saved filter remembers it.
- It also works on a phone and by keyboard.

## Out of scope

- Exporting results.

## Code areas

- `web/src/search`
- `internal/filters`

## Decisions needed

- Whether the address keeps the columns.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/f9-search-columns.md`.
3. Work on a branch named `f9-search-columns`. The pull request says `Closes #148`.
