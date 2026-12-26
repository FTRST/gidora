# F5: Screens

Issue: [#82](https://github.com/occupysaas/gidora/issues/82), part of [#35](https://github.com/occupysaas/gidora/issues/35)

- **Track:** F, Custom fields and screens
- **Size:** Large
- **Needs:** [F3](f3-fields-on-issues.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Administrators choose which fields the create form, the edit form and the issue page show, in which order, and which are required.
- This can differ by project and issue type. The server enforces required fields, for API clients too.
- Existing projects show the same fields as before.

## Out of scope

- Fields during a status change (F6).

## Code areas

- `internal/fields`
- `web/src/fields`, `web/src/issues`
- migrations

## Decisions needed

- How much of the documented screen schemes is worth having.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/f5-screens.md`, and get the maintainer's
   agreement before building.
3. Work on a branch named `f5-screens`. The pull request says `Closes #82`.
