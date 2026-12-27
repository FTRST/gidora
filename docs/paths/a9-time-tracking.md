# A9: Log work and track time

Issue: [#218](https://github.com/occupysaas/gidora/issues/218), part of [#41](https://github.com/occupysaas/gidora/issues/41)

- **Track:** A, REST API
- **Size:** Large
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Log time on an issue, change and delete it, with its own permissions.
- An original and a remaining estimate, shown on the issue and in JQL.
- Limit an entry to a role or group, as for comments. A hidden one stays out of sums.

## Out of scope

- Timesheets and bills.

## Code areas

- `internal/issues`, `internal/access`
- `web/src/issues`
- migrations

## Operations

From the public API descriptions, by operation ID. If one doesn't fit Gidora, leave it
out and say why in `docs/compat/decisions.md`.

`getSelectedTimeTrackingImplementation`, `selectTimeTrackingImplementation`, `getAvailableTimeTrackingImplementations`, `getSharedTimeTrackingConfiguration`, `setSharedTimeTrackingConfiguration`, `bulkDeleteWorklogs`, `getIssueWorklog`, `addWorklog`, `bulkMoveWorklogs`, `deleteWorklog`, `getWorklog`, `updateWorklog`, `getWorklogPropertyKeys`, `deleteWorklogProperty`, `getWorklogProperty`, `setWorklogProperty`, `getIdsOfWorklogsDeletedSince`, `getWorklogsForIds`, `getIdsOfWorklogsModifiedSince`, `getWorklogsByIssueIdAndWorklogId`

## Decisions needed

- How many hours a day and days a week have.
- Whether sums that leave out hidden entries say so.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a9-time-tracking.md`.
3. Work on a branch named `a9-time-tracking`. The pull request says `Closes #218`.
