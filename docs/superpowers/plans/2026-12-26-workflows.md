# Workflows implementation plan

- [x] In internal/server/workflows_test.go and web/mock/server.test.ts assert
  move IDs, 404 and 403, atomic rejection, version conflicts and remapping.
  Adapt internal/server/statuses_test.go to configure its extra moves.
- [x] Add the workflows migration in internal/store/migrations and project
  status reads in internal/metadata/status.go. Use them in internal/projects/projects.go
  and internal/boards/boards.go.
- [x] Implement available moves and locked saves in internal/issues/issues.go,
  transitions.go and rank.go. Follow offered moves in internal/demo/demo.go.
- [x] Register internal/workflows/{service,graph,status}.go in internal/server/server.go.
  Add GET and PUT with workflowId and statusMappings in api/overlay.json.
- [x] Mirror in web/mock/{data,handlers,views,jql,workflows,contract}.ts.
  Update CHANGELOG.md, docs/known-gaps.md and docs/compat/decisions.md.

## Review Focus

Duplicate IDs, cycles without a path in, empty rules, former keys, cross-project
anchors, concurrent removals, shared workflows, reset and missing mappings.
