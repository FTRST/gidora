# N10: Mention groups, and mentions in custom fields

Issue: [#153](https://github.com/occupysaas/gidora/issues/153), left open by [#36](https://github.com/occupysaas/gidora/issues/36)

- **Track:** N, Notifications
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Mention a group in descriptions and comments. Only members who can see the issue are notified.
- Mentions work in long text fields that administrators add.

## Out of scope

- Mentioning everyone.

## Code areas

- `internal/issues`, `internal/notifications`
- `web/src/richtext`

## Decisions needed

- Who may mention which groups, and a limit for large ones.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/n10-more-mentions.md`.
3. Work on a branch named `n10-more-mentions`. The pull request says `Closes #153`.
