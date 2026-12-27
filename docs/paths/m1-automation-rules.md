# M1: Rules in the server

Issue: [#204](https://github.com/occupysaas/gidora/issues/204), part of [#38](https://github.com/occupysaas/gidora/issues/38)

- **Track:** M, Automation
- **Size:** Large
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A rule has an event (created, changed, moved or commented), conditions in JQL, and actions: change fields, assign, move, comment.
- Rules run after the change, survive a restart and never run twice for the same event.
- A rule can't start itself or others without end. One that goes wrong again and again is turned off and says so.
- The history shows that a rule made a change.

## Out of scope

- A page for rules (M2).
- Rules on a schedule (M3).
- Email and web requests (M4).

## Code areas

- `internal/automation`, new
- `internal/issues`, `internal/workflows`
- migrations

## Decisions needed

- In whose name a rule acts, and that it never does more than its author may.
- Whether project administrators can make rules, or only server administrators.
- How this shares its actions with the ones after a move (S9).

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/m1-automation-rules.md`.
3. Work on a branch named `m1-automation-rules`. The pull request says `Closes #204`.
