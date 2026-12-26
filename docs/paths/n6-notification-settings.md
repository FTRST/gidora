# N6: Settings for notifications

Issue: [#89](https://github.com/occupysaas/gidora/issues/89), part of [#36](https://github.com/occupysaas/gidora/issues/36)

- **Track:** N, Notifications
- **Size:** Small
- **Needs:** [N3](n3-notification-list.md), [N5](n5-email.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Each person chooses which events reach them, in the app and by email.
- Sensible defaults, so that nobody has to visit this page.

## Out of scope

- Settings for a whole project.

## Code areas

- `internal/notifications`
- `web/src/account`

## Decisions needed

- Which choices to offer without making the page long.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/n6-notification-settings.md`, and get the maintainer's
   agreement before building.
3. Work on a branch named `n6-notification-settings`. The pull request says `Closes #89`.
