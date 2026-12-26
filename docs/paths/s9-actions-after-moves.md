# S9: Actions after a move

Issue: [#136](https://github.com/occupysaas/gidora/issues/136), left open by [#33](https://github.com/occupysaas/gidora/issues/33)

- **Track:** S, Statuses and workflows
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A move can set or clear a field, or assign the issue, as part of the same change.
- The history shows these changes. Someone's permissions can't be exceeded that way without the administrator's choice.

## Out of scope

- Rules that run on a schedule or on other events (#38).

## Code areas

- `internal/workflows`, `internal/issues`
- `web/src/workflows`

## Decisions needed

- Which actions to begin with.
- In whose name an action runs.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/s9-actions-after-moves.md`.
3. Work on a branch named `s9-actions-after-moves`. The pull request says `Closes #136`.
