# D3: Faster search for parts of names and texts

Issue: [#296](https://github.com/occupysaas/gidora/issues/296), part of [#43](https://github.com/occupysaas/gidora/issues/43)

- **Track:** D, Database
- **Size:** Medium
- **Needs:** [D2](d2-check-indexes.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Find the places that search for a part of a name or text by reading every row, such as people, projects, groups and filters.
- Use GIN or other kinds of index where they help as the database grows, for example with pg_trgm if the database has it.
- Results stay the same, in every language.

## Out of scope

- A separate search server.

## Code areas

- `internal/store`
- `internal/search`

## Decisions needed

- What happens on databases without the extension.
- How much slower writing may become.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/d3-faster-text-search.md`.
3. Work on a branch named `d3-faster-text-search`. The pull request says `Closes #296`.
