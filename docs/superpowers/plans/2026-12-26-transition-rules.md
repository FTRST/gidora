# Transition rules implementation plan

Goal: a workflow says who can make each move.
See [S5](../../designs/s5-transition-rules.md).

- [x] internal/server/conditions_test.go: moves on offer agree with moves that work,
  for the assignee, reporter, roles, groups and administrators. Bad conditions
  give 400. Deleting a named role gives 409.
- [x] internal/workflows/graph.go: `condition` reads a group or refuses it. `graph`
  checks the roles, which `save` locks.
- [x] internal/issues/transitions.go: `available` filters by permission and condition.
- [x] internal/projects/role_admin.go: `deleteRole` looks for workflows.
- [x] web/mock: the same rules in workflows.ts, roles.ts and handlers.ts. Test in
  server.test.ts.
- [x] web/src/workflows: `who` on `Move` in graph.ts, check boxes in MoveDialog.vue and
  a line in WorkflowEditor.vue. Messages on the board, issue and roles pages.
  Tests in graph.test.ts and web/e2e/conditions.spec.ts.
- [x] Changelog, decisions and known gaps.

## Review Focus

1. A condition that is accepted but not enforced, such as an unknown key or parameter.
2. Another way to change a status that doesn't ask `available`.
3. Deleting a role while a workflow that names it is being saved.
4. Someone who loses the role or the assignment while their move waits.
5. A null assignee, and conditions on the initial transition.
6. Conditions that get lost when a workflow is copied or edited.
