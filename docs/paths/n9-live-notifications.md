# N9: Notifications while the app is open, and on devices

Issue: [#152](https://github.com/occupysaas/gidora/issues/152), left open by [#36](https://github.com/occupysaas/gidora/issues/36)

- **Track:** N, Notifications
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- New notifications appear without reloading, and reading one in a tab updates the others.
- People can turn on notifications from their browser.

## Out of scope

- Apps for phones.

## Code areas

- `internal/notifications`
- `web/src/notifications`

## Decisions needed

- How the browser learns of news, and how many open connections a server can hold.
- Device alerts pass through the browser maker's service. What may they contain?

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/n9-live-notifications.md`.
3. Work on a branch named `n9-live-notifications`. The pull request says `Closes #152`.
