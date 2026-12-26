# F6: Fields during a status change

Issue: [#83](https://github.com/occupysaas/gidora/issues/83), part of [#35](https://github.com/occupysaas/gidora/issues/35)

- **Track:** F, Custom fields and screens
- **Size:** Medium
- **Needs:** [F5](f5-screens.md), [S2](s2-workflows.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A move can ask for fields, such as a resolution or a reason, and can require them.
- Moving on the board, the issue page and through the API all follow this. The move and the fields are saved together or not at all.

## Out of scope

- Actions after a move, which belong to automation.

## Code areas

- `internal/issues/transitions.go`
- `web/src/boards`, `web/src/issues`

## Decisions needed

- How dragging a card asks for fields without getting in the way.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/f6-fields-on-transitions.md`, and get the maintainer's
   agreement before building.
3. Work on a branch named `f6-fields-on-transitions`. The pull request says `Closes #83`.
