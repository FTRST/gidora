# Workflow editor implementation plan

Goal: edit a whole graph by keyboard, including replacements and shared statuses.
See [S3](../../designs/s3-workflow-editor.md). Web paths below start in web/src.

- [x] Write internal/server/workflow_name_test.go and web/e2e/workflows.spec.ts.
  Assert member reads, outsider 404, denied writes, saved moves, version
  conflicts, project replacements and width and axe checks.
- [x] Return workflowName beside workflowId in internal/workflows/service.go
  and web/mock/workflows.ts. Keep project visibility checks.
- [x] Add workflows/graph.ts for graph conversion and reachability.
  Cover parallel IDs and cycles in workflows/graph.test.ts. Load assignments,
  statuses and definitions in workflows/catalog.ts.
- [x] Wire router.ts and pages/AccountPage.vue to workflows/WorkflowsPage.vue.
  Add workflows/WorkflowList.vue for create and delete, workflows/WorkflowEditor.vue
  for drafts, workflows/StatusDialog.vue and workflows/MoveDialog.vue for edits,
  and ui/CheckBox.vue for sources.
- [x] Share workflows/Replacements.vue with workflows/ProjectWorkflow.vue in
  projects/ProjectPage.vue. Send defaultStatusMappings or statusMappings.
- [x] Translate locales/{en,de,fr,pt-BR,he}.json. Update CHANGELOG.md,
  docs/compat/decisions.md and docs/known-gaps.md. Run allowed checks only.

## Review Focus

1. Two moves into one target and IDs beyond JavaScript integer precision.
2. A removed start or the only path into a cycle.
3. Replacements pointing to new statuses or removed again.
4. A stale graph, rejected shared edit or project disappearing during load.
5. Long names, mixed direction and duplicate names ignoring case.
