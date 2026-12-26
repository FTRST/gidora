# F1: Custom fields in the server

Issue: [#78](https://github.com/occupysaas/gidora/issues/78), part of [#35](https://github.com/occupysaas/gidora/issues/35)

- **Track:** F, Custom fields and screens
- **Size:** Large
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Administrators define fields: text, number, date, one choice, several choices, and people.
- Issues store their values. Creating, reading and editing issues, the create metadata, the field list and the history include them, in the documented format.
- Values are checked, and errors name the field.

## Out of scope

- Pages (F2, F3).
- Search (F4).
- Calculated fields.

## Code areas

- `internal/fields`, `internal/issues`, `internal/metadata`
- `api/operations.json`
- migrations

## Decisions needed

- How values are stored so that F4 can search and sort them quickly.
- What happens to values when a field is deleted.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/f1-custom-fields.md`, and get the maintainer's
   agreement before building.
3. Work on a branch named `f1-custom-fields`. The pull request says `Closes #78`.
