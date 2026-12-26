# S5: Rules for status changes

Issue: [#74](https://github.com/occupysaas/gidora/issues/74), part of [#33](https://github.com/occupysaas/gidora/issues/33)

- **Track:** S, Statuses and workflows
- **Size:** Medium
- **Needs:** [S2](s2-workflows.md), [P4](p4-custom-roles.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Conditions on a move: who may make it, by role, or as the assignee or reporter.
- The server enforces them, and the board, issue page and API offer only the moves that are allowed.
- The editor shows and changes them.

## Out of scope

- Asking for fields during a move (F6).
- Actions after a move, which belong to automation.

## Code areas

- `internal/workflows`, `web/src/workflows`
- migrations

## Decisions needed

- Which conditions to start with.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/s5-transition-rules.md`, and get the maintainer's
   agreement before building.
3. Work on a branch named `s5-transition-rules`. The pull request says `Closes #74`.
