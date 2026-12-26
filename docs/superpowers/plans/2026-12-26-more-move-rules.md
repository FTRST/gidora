# More move rules

[Design](../../designs/s7-more-move-rules.md)

## Tasks

- [x] `internal/server/move_rules_test.go`: for each rule, the moves on offer agree
  with the moves that work. Nesting, refusals, limits, locks, deletion and reasons.
  `internal/rules/rules_test.go`: trees, unknown rules and operations without a database.
- [x] `internal/rules/rules.go`: `Parse(json.RawMessage) (*Group, error)`,
  `(*Group).Names(parameter) []string` and
  `(*Group).Check(Person) (needs []Need, ok bool)`.
- [x] `internal/workflows/graph.go`: read conditions with `rules.Parse` and check that
  every name exists, under locks on groups and roles.
- [x] `internal/issues/transitions.go`: `moves` checks every move. `available` keeps
  those that work and `unavailable` answers with the others.
- [x] `internal/access`: `NamedInMoves` finds names in stored trees. `LockRoles` locks
  groups that the workflow names. Deleting a role or group asks for them.
- [x] `api/overlay.json`: `getUnavailableMoves`, then regenerate.
- [x] `web/mock/rules.ts` with the same checks, used by workflows, roles and groups.
- [x] `web/src/workflows/rules.ts` and `RuleEditor.vue`, used by `MoveDialog.vue` and
  `WorkflowEditor.vue`. `web/src/issues/UnavailableMoves.vue` on the issue page.
- [x] `web/src/workflows/rules.test.ts`, `web/e2e/move-rules.spec.ts`, and the changes in
  `graph.test.ts` and `conditions.spec.ts`.
- [x] Five languages, decisions, known gaps and changelog.

## Review Focus

1. Something accepted but not enforced: another letter case, an unknown key next to a
   known one, an empty nested group, `any` in small letters.
2. A rule under `ALL` that names several roles. One of them is enough.
3. A stored rule or operation that the evaluator doesn't know.
4. Someone who leaves a group that only the workflow names while their move waits.
5. A group deleted while a workflow that names it is saved.
6. A permission read from the session instead of the database.
7. Reasons that name a person, or that reach someone who can't change the status.
8. The editor losing a nested group, or a rule that was chosen but not added.
