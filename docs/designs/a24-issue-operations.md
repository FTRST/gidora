# A24 Issue operations

[Issue 233](https://github.com/occupysaas/gidora/issues/233) · [Plan](../superpowers/plans/2026-12-27-issue-operations.md)

## Why

Clients need to read related work together, check queries and inspect workflows
without changing a project. A missing result must say nothing about private work.

## Decisions

| Operation | Choice and reason |
|---|---|
| getCommentsByIds | Select up to 1000 IDs together with the comment and issue guards. |
| getBulkChangelogs | Filter visible changes before paging by time, issue and change ID. Accept 1000 issues and ten fields. |
| getChangeLogsByIds | Share the history filter so private links disappear too. |
| matchIssues | Compile up to ten searches and match up to 50 IDs together. Keep errors per query. |
| getIssuePickerResource | Search listed work by key and summary with optional JQL. There is no viewing history. |
| getAutoCompletePost | Use the GET catalog because fields are shared. |
| sanitiseJqlQueries | Resolve up to 20 distinct query and account pairs, grouped by recipient. Use only what the caller sees. Compare with the recipient, anonymous by default. Require server administration for another account. Fail closed on ambiguous references. |
| migrateQueries | Omit. There are no legacy user keys. |
| getAuditEntries | Omit. We have no log of queries affected by search changes. |
| getIssueLimitReport | Omit. No index of per-issue count breaches. |
| getIssueAdfLimitReport | Omit. No indexed report of rich text sizes. |
| expandAttachmentForHumans | Include attachment details and a bounded ZIP directory. |
| expandAttachmentForMachines | Use the same ranged reader. Never inflate or follow file paths. |
| getStatus | Prefer ID to name. Require use in a visible project. |
| getStatusCategory | Use the shared category IDs and keys. |
| getStatusesByName | Match global statuses by name. Check visibility for a project filter. |
| getProjectIssueTypeUsagesForStatus | Test membership in each type's effective workflow. |
| getProjectUsagesForStatus | Count a project once across visible mappings. |
| getWorkflowUsagesForStatus | Use the administrator catalog including unused workflows. |
| getWorkflowProjectIssueTypeUsages | Apply overrides before the default. |
| getProjectUsagesForWorkflow | Page visible project assignments. |
| getWorkflowSchemeUsagesForWorkflow | Check default and overrides in the administrator catalog. |
| readWorkflowFromHistory | Store complete versions at publication. The audit log lacks rules. |
| listWorkflowHistory | Keep at most 20 versions per live workflow and show at most a year. Never guess past dates. |
| workflowCapabilities | Describe global rules supported by the graph writer. |
| copyWorkflow | Share status IDs and validate the new graph through create. |
| validateCreateWorkflows | Roll back a real save so validation cannot drift. |
| validateUpdateWorkflows | Roll back migrations too, including their history. |
| readWorkflowPreviews | Restrict to a visible administered project and omit rule configuration. |

## What changes

Extend the API, existing route groups and mock. Label version numbers in the administration log. No new page. Snapshot completed
graphs after saves, renames and imports in their transaction. Cascade on deletion.
Keep the catalog lock order, starting with 712403, then projects, workflows and
affected issues in ID order. Snapshots come last and need no separate lock.

## Tests

Check hidden work, private comments, bad lists, paging, damaged archives, mixed
schemes, stale saves, copy isolation and rollback. Exercise mock requests too.

## Left for later

History before capture began, unsupported reports, ZIP64 and recent views.
