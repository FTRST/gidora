# M2: Page to manage rules

Issue: [#205](https://github.com/occupysaas/gidora/issues/205), part of [#38](https://github.com/occupysaas/gidora/issues/38)

- **Track:** M, Automation
- **Size:** Large
- **Needs:** [M1](m1-automation-rules.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Create, change, turn off and delete rules, by keyboard and on a phone.
- Try a rule on an issue without changing anything.
- See when a rule ran, for which issue, and what went wrong. Issues that someone can't see stay hidden there too.

## Out of scope

- Drawing rules as a diagram.

## Code areas

- `web/src/automation`, new

## Decisions needed

- How long the list of past runs goes back.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/m2-automation-pages.md`.
3. Work on a branch named `m2-automation-pages`. The pull request says `Closes #205`.
