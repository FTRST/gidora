# A4: Links between issues

Issue: [#213](https://github.com/occupysaas/gidora/issues/213), part of [#41](https://github.com/occupysaas/gidora/issues/41)

- **Track:** A, REST API
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Link two issues, such as "blocks", on the issue page and through the documented operations.
- Administrators manage the kinds of links.
- Find linked issues with JQL.
- A link to an issue that someone can't see doesn't show that it exists.

## Out of scope

- Parents and sub-tasks (A6).

## Code areas

- `internal/issues`, `internal/search`
- `web/src/issues`
- migrations

## Operations

From the public API descriptions, by operation ID. If one doesn't fit Gidora, leave it
out and say why in `docs/compat/decisions.md`.

`linkIssues`, `deleteIssueLink`, `getIssueLink`, `getIssueLinkTypes`, `createIssueLinkType`, `deleteIssueLinkType`, `getIssueLinkType`, `updateIssueLinkType`

## Decisions needed

- What a move can check about linked issues, if anything.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a4-issue-links.md`.
3. Work on a branch named `a4-issue-links`. The pull request says `Closes #213`.
