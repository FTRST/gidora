# A12: Votes on issues

Issue: [#221](https://github.com/occupysaas/gidora/issues/221), part of [#41](https://github.com/occupysaas/gidora/issues/41)

- **Track:** A, REST API
- **Size:** Small
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- People can vote for an issue and take it back. The issue shows how many did, and who, to those who may see it.
- Find issues by votes with JQL.

## Out of scope

- Voting on comments.

## Code areas

- `internal/issues`, `internal/search`
- `web/src/issues`

## Operations

From the public API descriptions, by operation ID. If one doesn't fit Gidora, leave it
out and say why in `docs/compat/decisions.md`.

`removeVote`, `getVotes`, `addVote`

## Decisions needed

- Whether people can vote for their own or finished issues.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a12-issue-likes.md`.
3. Work on a branch named `a12-issue-likes`. The pull request says `Closes #221`.
