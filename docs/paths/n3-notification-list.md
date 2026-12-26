# N3: Notifications in the app

Issue: [#86](https://github.com/occupysaas/gidora/issues/86), part of [#36](https://github.com/occupysaas/gidora/issues/36)

- **Track:** N, Notifications
- **Size:** Medium
- **Needs:** [N2](n2-notification-events.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A button in the header shows how many are unread, and opens a list that links to each issue.
- Mark one or all as read. New ones appear without reloading the page, and a screen reader isn't interrupted.
- It fits the header on a phone.

## Out of scope

- Messages from the browser or a phone app.

## Code areas

- `web/src/notifications`, `web/src/App.vue`

## Decisions needed

- How the page learns about new ones.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/n3-notification-list.md`, and get the maintainer's
   agreement before building.
3. Work on a branch named `n3-notification-list`. The pull request says `Closes #86`.
