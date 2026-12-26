# N5: Email

Issue: [#88](https://github.com/occupysaas/gidora/issues/88), part of [#36](https://github.com/occupysaas/gidora/issues/36)

- **Track:** N, Notifications
- **Size:** Large
- **Needs:** [N2](n2-notification-events.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Settings for an SMTP server, and a way to send a test message. Without them Gidora works as today.
- Notifications go out by email in the reader's language, as text and HTML. Failed messages are tried again, and none is sent twice on purpose.
- Invitations and password links can be sent by email.
- Every notification email has a way to stop them.

## Out of scope

- Creating issues or comments from email.

## Code areas

- `internal/mail`, `internal/notifications`, `internal/auth`
- migrations

## Decisions needed

- How the SMTP password is stored.
- Where people's language is stored, since only the browser knows it now.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/n5-email.md`, and get the maintainer's
   agreement before building.
3. Work on a branch named `n5-email`. The pull request says `Closes #88`.
