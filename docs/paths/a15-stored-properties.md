# A15: Data that programs keep on issues and projects

Issue: [#223](https://github.com/occupysaas/gidora/issues/223), part of [#41](https://github.com/occupysaas/gidora/issues/41)

- **Track:** A, REST API
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- The documented operations to store small JSON values on issues, comments, projects, people, boards and sprints.
- Whoever can't see the thing can't see its data. Deleting the thing deletes the data.
- Limits for the size and number.

## Out of scope

- Finding issues by these values.
- Data on work logs, types and dashboards, which comes with those items.

## Code areas

- `internal/properties`, new
- migrations

## Operations

From the public API descriptions, by operation ID. If one doesn't fit Gidora, leave it
out and say why in `docs/compat/decisions.md`.

`getCommentPropertyKeys`, `deleteCommentProperty`, `getCommentProperty`, `setCommentProperty`, `bulkSetIssuesPropertiesList`, `bulkSetIssuePropertiesByIssue`, `bulkDeleteIssueProperty`, `bulkSetIssueProperty`, `getIssuePropertyKeys`, `deleteIssueProperty`, `getIssueProperty`, `setIssueProperty`, `getProjectPropertyKeys`, `deleteProjectProperty`, `getProjectProperty`, `setProjectProperty`, `getUserPropertyKeys`, `deleteUserProperty`, `getUserProperty`, `setUserProperty`, `getBoardPropertyKeys`, `deleteBoardProperty`, `getBoardProperty`, `setBoardProperty`, `getPropertiesKeys`, `deleteProperty`, `getProperty`, `setProperty`

## Decisions needed

- Who may change values on a person or a project.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a15-stored-properties.md`.
3. Work on a branch named `a15-stored-properties`. The pull request says `Closes #223`.
