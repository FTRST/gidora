# N7: Daily summary, quiet hours and settings for a project

Issue: [#150](https://github.com/occupysaas/gidora/issues/150), left open by [#36](https://github.com/occupysaas/gidora/issues/36)

- **Track:** N, Notifications
- **Size:** Large
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Get one email a day instead of one for each event.
- Quiet hours, when nothing is sent.
- Different choices for single projects.

## Out of scope

- Notifications on devices (N9).

## Code areas

- `internal/notifications`, `internal/mail`
- `web/src/account`

## Decisions needed

- Where someone's time zone comes from.
- What a summary shows after someone loses access to an issue.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/n7-quiet-notifications.md`.
3. Work on a branch named `n7-quiet-notifications`. The pull request says `Closes #150`.
