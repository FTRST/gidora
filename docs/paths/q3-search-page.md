# Q3: Search page

Issue: [#16](https://github.com/occupysaas/gidora/issues/16)

- **Track:** Q, Search
- **Size:** Medium
- **Needs:** [Q2](q2-search-api.md), [C5](c5-app-shell.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A results list with simple filter controls and a JQL box.
- Links that keep the search, and results that work on a phone.

## Out of scope

- Saving a search (Q4).

## Code areas

- `web/src/search`

## Decisions needed

- How the filter controls and the JQL box stay in step.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/q3-search-page.md`.
3. Work on a branch named `q3-search-page`. The pull request says `Closes #16`.
