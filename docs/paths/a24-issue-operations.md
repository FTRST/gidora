# A24: Remaining operations for issues, search and workflows

Issue: [#233](https://github.com/occupysaas/gidora/issues/233), part of [#41](https://github.com/occupysaas/gidora/issues/41)

- **Track:** A, REST API
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- The operations that finished areas left out: several comments or histories at once, checking and cleaning JQL, choosing an issue by text, looking inside a zip file, statuses by name, where a status or workflow is used, and a workflow's history.
- Each follows the same permissions as the operation next to it.

## Out of scope

- Operations that the public description marks as deprecated.

## Code areas

- `internal/issues`, `internal/search`, `internal/workflows`, `internal/attachments`

## Operations

From the public API descriptions, by operation ID. If one doesn't fit Gidora, leave it
out and say why in `docs/compat/decisions.md`.

`expandAttachmentForHumans`, `expandAttachmentForMachines`, `getBulkChangelogs`, `getCommentsByIds`, `getAuditEntries`, `getIssueAdfLimitReport`, `getIssueLimitReport`, `getIssuePickerResource`, `getChangeLogsByIds`, `getAutoCompletePost`, `matchIssues`, `migrateQueries`, `sanitiseJqlQueries`, `getStatus`, `getStatusCategory`, `getStatusesByName`, `getProjectIssueTypeUsagesForStatus`, `getProjectUsagesForStatus`, `getWorkflowUsagesForStatus`, `readWorkflowFromHistory`, `listWorkflowHistory`, `getWorkflowProjectIssueTypeUsages`, `getProjectUsagesForWorkflow`, `getWorkflowSchemeUsagesForWorkflow`, `workflowCapabilities`, `copyWorkflow`, `validateCreateWorkflows`, `readWorkflowPreviews`, `validateUpdateWorkflows`

## Decisions needed

- Which workflow operations make sense without a workflow for each type (A18).

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a24-issue-operations.md`.
3. Work on a branch named `a24-issue-operations`. The pull request says `Closes #233`.
