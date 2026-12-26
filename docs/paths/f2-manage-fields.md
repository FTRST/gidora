# F2: Page to manage custom fields

Issue: [#79](https://github.com/occupysaas/gidora/issues/79), part of [#35](https://github.com/occupysaas/gidora/issues/35)

- **Track:** F, Custom fields and screens
- **Size:** Medium
- **Needs:** [F1](f1-custom-fields.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A page where server administrators add, rename and delete fields, and add, order and retire choices.
- Before deleting, it says how many issues have a value.

## Out of scope

- Choosing where a field appears (F5).

## Code areas

- `web/src/fields`

## Decisions needed

- Whether a field name can be translated.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/f2-manage-fields.md`, and get the maintainer's
   agreement before building.
3. Work on a branch named `f2-manage-fields`. The pull request says `Closes #79`.
