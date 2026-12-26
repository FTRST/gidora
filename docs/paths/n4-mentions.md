# N4: Mentions

Issue: [#87](https://github.com/occupysaas/gidora/issues/87), part of [#36](https://github.com/occupysaas/gidora/issues/36)

- **Track:** N, Notifications
- **Size:** Medium
- **Needs:** [N2](n2-notification-events.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Typing `@` in a description or comment offers people who can see the issue. It works by keyboard and with a screen reader.
- Mentions are saved in the documented rich text format, and shown with the person's current name.
- The mentioned person gets a notification, and starts watching.

## Out of scope

- Mentioning groups.

## Code areas

- `web/src/richtext`, `internal/notifications`

## Decisions needed

- What happens to a mention of someone who can't see the issue.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/n4-mentions.md`, and get the maintainer's
   agreement before building.
3. Work on a branch named `n4-mentions`. The pull request says `Closes #87`.
