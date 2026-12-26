# B6: Choose the sprint on an issue

Issue: [#162](https://github.com/occupysaas/gidora/issues/162), left open by [#13](https://github.com/occupysaas/gidora/issues/13)

- **Track:** B, Boards
- **Size:** Small
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Choose an issue's sprint on its page and when creating it, for people who may schedule issues.
- Only active and future sprints of the project are offered.

## Out of scope

- Several sprints at once.

## Code areas

- `internal/issues`
- `web/src/issues`

## Decisions needed

- Whether screens can show, hide or require it like other fields.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/b6-sprint-field.md`.
3. Work on a branch named `b6-sprint-field`. The pull request says `Closes #162`.
