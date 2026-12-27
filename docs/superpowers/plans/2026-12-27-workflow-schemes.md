# Workflow schemes

1. Add internal/server/workflow_schemes_test.go. Assert 404 for hidden
   projects, 403 for members, rollback for missing replacements and 409 on replay.
2. Add workflow_schemes.sql under internal/store/migrations and schemeRoutes in
   internal/workflows/schemes.go. Register through service.go. Update
   api/operations.json and internal/server/administration_test.go.
3. Use the effective workflow in internal/issues/{issues,rank,transitions}.go,
   internal/access/access.go, internal/metadata/status.go, internal/projects/projects.go,
   internal/jira/{project,workflow}.go and internal/workflows/{service,status,restore}.go.
   Check board union, status history and initial moves.
4. Add web/src/workflows/Schemes.vue to WorkflowsPage.vue and ProjectWorkflow.vue,
   web/mock/workflows.ts and web/e2e/workflow-schemes.spec.ts. Check localized
   names, keyboard access, narrow screens and failed saves.
5. Update compatibility notes, gaps and changelog. Run static checks and builds.

## Review Focus

Former keys, zero bytes, duplicate types, empty overrides, hidden issues,
concurrent publication, deleted projects and changes across done categories.
