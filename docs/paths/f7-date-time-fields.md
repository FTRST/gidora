# F7: Fields with a date and a time

Issue: [#146](https://github.com/occupysaas/gidora/issues/146), left open by [#35](https://github.com/occupysaas/gidora/issues/35)

- **Track:** F, Custom fields and screens
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A custom field for a date with a time, in forms, on issues, in search results, in the history and in JQL.
- Each person sees it in their own time zone.

## Out of scope

- Changing how dates in JQL are counted for other fields.

## Code areas

- `internal/fields`, `internal/issues`, `internal/jql`
- `web/src/issues`

## Decisions needed

- Where someone's time zone comes from.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/f7-date-time-fields.md`.
3. Work on a branch named `f7-date-time-fields`. The pull request says `Closes #146`.
