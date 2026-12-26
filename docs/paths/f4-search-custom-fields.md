# F4: Search by custom fields

Issue: [#81](https://github.com/occupysaas/gidora/issues/81), part of [#35](https://github.com/occupysaas/gidora/issues/35)

- **Track:** F, Custom fields and screens
- **Size:** Medium
- **Needs:** [F1](f1-custom-fields.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- JQL finds custom fields by name and by `cf[10001]`, with the operators that suit their type, and can sort by them.
- Two fields with the same name give a clear error or a documented choice.
- Search results can show them.

## Out of scope

- Suggestions while typing.

## Code areas

- `internal/jql`, `internal/search`
- `web/src/search`

## Decisions needed

- Which indexes keep it fast.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/f4-search-custom-fields.md`, and get the maintainer's
   agreement before building.
3. Work on a branch named `f4-search-custom-fields`. The pull request says `Closes #81`.
