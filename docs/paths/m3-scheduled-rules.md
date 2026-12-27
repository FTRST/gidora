# M3: Rules on a schedule

Issue: [#206](https://github.com/occupysaas/gidora/issues/206), part of [#38](https://github.com/occupysaas/gidora/issues/38)

- **Track:** M, Automation
- **Size:** Medium
- **Needs:** [M1](m1-automation-rules.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Run a rule every day or week for the issues that a JQL query finds, such as reminding or closing.
- After a stop, a missed time runs once and not many times.
- A limit for the issues of one run.

## Out of scope

- Times by the minute.

## Code areas

- `internal/automation`

## Decisions needed

- Whose time zone counts.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/m3-scheduled-rules.md`.
3. Work on a branch named `m3-scheduled-rules`. The pull request says `Closes #206`.
