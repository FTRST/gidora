# A18: A workflow for each issue type

Issue: [#226](https://github.com/occupysaas/gidora/issues/226), part of [#41](https://github.com/occupysaas/gidora/issues/41)

- **Track:** A, REST API
- **Size:** Large
- **Needs:** [A5](a5-issue-types.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A project can use different workflows for different issue types, through documented schemes that projects can share.
- Changing a scheme in use asks where issues go whose status is gone, and changes them all or none.
- The board works with several workflows at once.

## Out of scope

- Workflows for single issues.

## Code areas

- `internal/workflows`, `internal/projects`, `internal/boards`
- `web/src/workflows`
- migrations

## Operations

From the public API descriptions, by operation ID. If one doesn't fit Gidora, leave it
out and say why in `docs/compat/decisions.md`.

`getAllWorkflowSchemes`, `createWorkflowScheme`, `getWorkflowSchemeProjectAssociations`, `assignSchemeToProject`, `switchWorkflowSchemeForProject`, `readWorkflowSchemes`, `updateSchemes`, `getRequiredWorkflowSchemeMappings`, `deleteWorkflowScheme`, `getWorkflowScheme`, `updateWorkflowScheme`, `createWorkflowSchemeDraftFromParent`, `deleteDefaultWorkflow`, `getDefaultWorkflow`, `updateDefaultWorkflow`, `deleteWorkflowSchemeDraft`, `getWorkflowSchemeDraft`, `updateWorkflowSchemeDraft`, `deleteDraftDefaultWorkflow`, `getDraftDefaultWorkflow`, `updateDraftDefaultWorkflow`, `deleteWorkflowSchemeDraftIssueType`, `getWorkflowSchemeDraftIssueType`, `setWorkflowSchemeDraftIssueType`, `publishDraftWorkflowScheme`, `deleteDraftWorkflowMapping`, `getDraftWorkflow`, `updateDraftWorkflowMapping`, `deleteWorkflowSchemeIssueType`, `getWorkflowSchemeIssueType`, `setWorkflowSchemeIssueType`, `deleteWorkflowMapping`, `getWorkflow`, `updateWorkflowMapping`, `getProjectUsagesForWorkflowScheme`

## Decisions needed

- How this fits the drafts of S10.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a18-workflow-schemes.md`.
3. Work on a branch named `a18-workflow-schemes`. The pull request says `Closes #226`.
