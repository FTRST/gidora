# Workflow names and safe saves implementation plan

Goal: rename workflows, and tell the second of two people who save at once.
See [S6](../../designs/s6-workflow-names.md).

- [x] Contract: api/overlay.json, then regenerate. `renameWorkflow` takes and returns
  `WorkflowName {name, version}`. `saveStatuses` takes `StatusEdits`, where each status has
  `seen`. `setProjectWorkflow` gets `seenWorkflowId` and `setBoardColumns` gets `seen`.
- [x] internal/server/safe_saves_test.go. Rename: outsider and member 403, bad names 400 at
  `name`, unknown ID 404, no version 400, old version 409, new version returned, graph
  update with the old version 409, Default. Saves: a stale value gives 409 and changes
  nothing, the current one works, leaving it out works. Two savers at once: one 204, one 409.
- [x] internal/server/jira_import_test.go: an import goes on after a rename between two pages.
- [x] internal/workflows/service.go: `rename`, the new routes and `assign`.
  internal/workflows/status.go: `unchanged` before `updateStatuses` runs.
- [x] internal/boards/columns.go: compare `seen` in the transaction of `setColumns`.
- [x] web/mock/workflows.ts and handlers.ts: the same rules. Examples and one test in
  server.test.ts.
- [x] web/src/workflows: RenameDialog.vue, used by WorkflowEditor.vue. `seen` in the
  editor and in ProjectWorkflow.vue. web/src/boards/ColumnsPage.vue. Messages in five languages.
- [x] web/e2e/workflow-names.spec.ts: rename with a draft open, taken name, conflicts in all
  four places keep the text, loading shows the current version, width and accessibility.
- [x] Changelog, decisions and known gaps.

## Review Focus

1. A conflict that is checked outside the lock, so that two savers both pass.
2. A retry after a failed shared edit that sends the current value as the seen one.
3. Columns that nobody chose, compared with the same columns chosen by hand.
4. A name that differs only in case, or that the database compares differently from Go.
5. Renaming with unsaved changes: the draft must survive and its next save must work.
6. A 409 that hides a missing permission or a project that the person can't see.
