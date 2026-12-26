# F3: Custom fields on issues

Issue: [#80](https://github.com/occupysaas/gidora/issues/80), part of [#35](https://github.com/occupysaas/gidora/issues/35)

- **Track:** F, Custom fields and screens
- **Size:** Medium
- **Needs:** [F1](f1-custom-fields.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- The issue page and the create and edit forms show custom fields, with a fitting control for each type.
- Editing in place works as for built-in fields, and the history names the field.
- Forms stay usable with 30 fields, on a phone too.

## Out of scope

- Choosing which fields a form shows (F5).

## Code areas

- `web/src/issues`

## Decisions needed

- Where custom fields go on the issue page.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/f3-fields-on-issues.md`, and get the maintainer's
   agreement before building.
3. Work on a branch named `f3-fields-on-issues`. The pull request says `Closes #80`.
