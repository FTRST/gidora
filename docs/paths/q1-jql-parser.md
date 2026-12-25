# Q1: JQL parser

Issue: [#14](https://github.com/occupysaas/gidora/issues/14)

- **Track:** Q, Search
- **Size:** Medium
- **Needs:** [C4](c4-issue-core.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A parser for a basic subset of JQL: field comparisons, `AND`, `OR`, `NOT`, `IN`, `IS EMPTY`, text match and `ORDER BY`.
- Errors that say where the problem is.
- Written from the public JQL documentation.

## Out of scope

- Running queries (Q2).
- JQL functions beyond `currentUser()`.

## Code areas

- `internal/jql`

## Decisions needed

- The exact list of fields and operators for 0.1.0.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/q1-jql-parser.md`.
3. Work on a branch named `q1-jql-parser`. The pull request says `Closes #14`.
