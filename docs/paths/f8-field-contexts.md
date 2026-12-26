# F8: Different choices for each project

Issue: [#147](https://github.com/occupysaas/gidora/issues/147), left open by [#35](https://github.com/occupysaas/gidora/issues/35)

- **Track:** F, Custom fields and screens
- **Size:** Large
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A custom field can have its own choices and default value for some projects or issue types.
- A field can be limited to some projects.
- Screens, search and existing values keep working when that changes.

## Out of scope

- Calculated fields.

## Code areas

- `internal/fields`
- `web/src/fields`
- migrations

## Decisions needed

- What happens to a value that is no longer a choice.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/f8-field-contexts.md`.
3. Work on a branch named `f8-field-contexts`. The pull request says `Closes #147`.
