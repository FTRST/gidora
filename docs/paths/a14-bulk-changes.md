# A14: Change many issues at once

Issue: [#222](https://github.com/occupysaas/gidora/issues/222), part of [#41](https://github.com/occupysaas/gidora/issues/41)

- **Track:** A, REST API
- **Size:** Large
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Choose issues in search results, then edit, move, watch or delete them together.
- It runs in the background, shows its progress, and lists what failed and why.
- Each issue is checked for its own permissions. People get few notifications instead of hundreds.

## Out of scope

- Undoing it.

## Code areas

- `internal/issues`
- `web/src/search`
- migrations

## Operations

From the public API descriptions, by operation ID. If one doesn't fit Gidora, leave it
out and say why in `docs/compat/decisions.md`.

`submitBulkDelete`, `getBulkEditableFields`, `submitBulkEdit`, `submitBulkMove`, `getAvailableTransitions`, `submitBulkTransition`, `submitBulkUnwatch`, `submitBulkWatch`, `getBulkOperationProgress`, `createIssues`, `bulkFetchIssues`, `getIsWatchingIssueBulk`, `getTask`, `cancelTask`

## Decisions needed

- The largest number of issues at once.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a14-bulk-changes.md`.
3. Work on a branch named `a14-bulk-changes`. The pull request says `Closes #222`.
