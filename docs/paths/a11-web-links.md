# A11: Links from issues to other pages

Issue: [#220](https://github.com/occupysaas/gidora/issues/220), part of [#41](https://github.com/occupysaas/gidora/issues/41)

- **Track:** A, REST API
- **Size:** Small
- **Needs:** [A4](a4-issue-links.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Add a web address with a title to an issue, next to its linked issues.
- The documented operations for remote links.
- Gidora never opens the address itself.

## Out of scope

- Previews of other pages.

## Code areas

- `internal/issues`
- `web/src/issues`

## Operations

From the public API descriptions, by operation ID. If one doesn't fit Gidora, leave it
out and say why in `docs/compat/decisions.md`.

`deleteRemoteIssueLinkByGlobalId`, `getRemoteIssueLinks`, `createOrUpdateRemoteIssueLink`, `deleteRemoteIssueLinkById`, `getRemoteIssueLinkById`, `updateRemoteIssueLink`

## Decisions needed

- Which kinds of addresses are allowed.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a11-web-links.md`.
3. Work on a branch named `a11-web-links`. The pull request says `Closes #220`.
