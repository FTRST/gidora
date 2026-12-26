# Plan: workflow diagram and drafts (S10)

Design: [s10-workflow-diagram.md](../../designs/s10-workflow-diagram.md).
Test suites run only in GitHub Actions.

## Task 1: contract and storage

- `api/overlay.json`: `getWorkflowDrafts`, `saveWorkflowDraft`, `discardWorkflowDraft`,
  `publishWorkflowDraft`; schemas `WorkflowDraft`, `WorkflowDraftChange`, `WorkflowDraftStatus`,
  `WorkflowDraftProblem`, `WorkflowDraftRevision`. Regenerate.
- `internal/store/migrations/*_workflow_drafts.sql`.

## Task 2: server

- `internal/workflows/graph.go`: `save(create bool)`, `loadNames()`, and `miss(problem, err)`, which
  returns the error, or notes the problem while a draft is being checked.
- `internal/workflows/drafts.go`: routes, `readDrafts`, `check`, `saveDraft`, `discardDraft`, `publish`.
- `internal/workflows/service.go`: a rename moves `base_version` along.
- `internal/server/workflow_drafts_test.go`: 401 and 403, not in published answers, 409 for each
  stale revision, two saves at once, each problem and its repair, publishing with mapping, new
  status and shared edit, rollback, moves that ignore the draft, rename.

## Task 3: mock server

- `web/mock/drafts.ts` with the same checks. Examples in `server.test.ts`, tests in `drafts.test.ts`.

## Task 4: diagram

- `web/src/workflows/layout.ts`: `layout(flow): { boxes, lines, dots, arrows, columns, rows }`, `path(from, to)`.
- `web/src/workflows/WorkflowDiagram.vue`: props `flow`; emits `status(id)`, `move(move)`.
- `layout.test.ts`: overlap, lines and boxes, connected paths, determinism, 50 statuses.

## Task 5: drafts in the app

- `drafts.ts`: `Draft`, `fromDraft`, `toDraft`, `remains(problem, flow)`; `drafts.test.ts`.
- `WorkflowEditor.vue`, `WorkflowsPage.vue`, `WorkflowList.vue`, `catalog.ts`, the route
  `/workflows/:id/draft`. `StatusDialog.vue`: references of new statuses that no draft uses yet.
- Five locales. `web/e2e/workflow-diagram.spec.ts`, `web/e2e/workflow-drafts.spec.ts`.

## Task 6: documents

`decisions.md`, `known-gaps.md`, `CHANGELOG.md`.

## Review Focus

- Can a draft, or a status that only it has, appear in any published answer?
- Can publishing save half of it, or skip a check that saving has?
- Discard and start again between two people's saves: is the first one told?
- A draft whose replacement points to a status that was deleted.
- A transition screen that the draft removed: does publishing bring the old one back?
- Two new statuses added in two sessions of the same draft: do they get the same reference?
- A name of 60 wide letters, one status, no moves, everything connected with everything.
