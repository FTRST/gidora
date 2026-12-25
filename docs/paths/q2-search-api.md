# Q2: Search API

Issue: [#15](https://github.com/occupysaas/gidora/issues/15)

- **Track:** Q, Search
- **Size:** Medium
- **Needs:** [Q1](q1-jql-parser.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Turn parsed JQL into safe, parameterized SQL.
- The documented v3 search endpoints, with paging and field selection.

## Out of scope

- A separate search service.

## Code areas

- `internal/search`

## Decisions needed

- Which of the documented search endpoints to support.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/q2-search-api.md`.
3. Work on a branch named `q2-search-api`. The pull request says `Closes #15`.
