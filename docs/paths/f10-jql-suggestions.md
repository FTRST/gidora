# F10: Suggestions while typing JQL

Issue: [#149](https://github.com/occupysaas/gidora/issues/149), left open by [#35](https://github.com/occupysaas/gidora/issues/35)

- **Track:** F, Custom fields and screens
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Suggest fields, operators, functions and values, with the documented operations.
- Values never reveal projects, people or labels that someone can't see.
- It works by keyboard, with a screen reader and in Hebrew.

## Out of scope

- Translating JQL.

## Code areas

- `internal/jql`, `internal/search`
- `web/src/search`

## Decisions needed

- Whether the server or the browser finds the place in an unfinished query.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/f10-jql-suggestions.md`.
3. Work on a branch named `f10-jql-suggestions`. The pull request says `Closes #149`.
