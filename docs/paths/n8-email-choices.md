# N8: More for email

Issue: [#151](https://github.com/occupysaas/gidora/issues/151), left open by [#36](https://github.com/occupysaas/gidora/issues/36)

- **Track:** N, Notifications
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Administrators can let emails contain the text of a comment. This is off at first.
- Invitations by email also work while passwords are turned off.
- Sign in to mail servers that require OAuth.

## Out of scope

- Answering by email.

## Code areas

- `internal/mail`, `internal/notifications`, `cmd/gidora`

## Decisions needed

- Where the OAuth token is kept and renewed.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/n8-email-choices.md`.
3. Work on a branch named `n8-email-choices`. The pull request says `Closes #151`.
