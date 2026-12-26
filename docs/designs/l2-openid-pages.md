# L2 – Sign-in button and linked accounts

Issue [#91](https://github.com/occupysaas/gidora/issues/91) · [Plan](../superpowers/plans/2026-12-26-openid-pages.md)

## Why

People need to find their organization's sign-in, recover from a failed
attempt and replace a link when the provider changes their identifier.

## Decisions

Keep the password form first. A normal link below it lets the browser follow
the provider's redirects. Save the local destination in the tab for a retry
because L1 returns only an error code. Translate a fixed list of codes and
replace the address so reloading dismisses the error.

Show the current issuer's link on Account. Only first sign-in can make one.
Require a browser session and the current password to remove it. A session
alone would let someone reopen matching by email. Lock the user through the
password check, deletion and end of other sessions. Keep API tokens.

Store an empty hash for new invitations. Keep the dummy password comparison
at sign-in to avoid revealing invitations by timing. Earlier releases stored
a random password hash that looks like a real one after restart. Never guess
which hashes to erase. The password check still protects those accounts.

Let server administrators remove another person's link in People, even for
an old issuer or an inactive account. They can issue a password link if needed.
End all that person's sessions. Sending administrators to Account for their
own link prevents bypassing the password check.

## What changes

Add session-only GET and DELETE on `/rest/gidora/1/oidc/link` and DELETE on
`/rest/gidora/1/people/{accountId}/oidc-link`. Only the administrator list
adds a link flag. No response contains the subject. The mock provider is opt-in.

## Tests

Check password and session rules against PostgreSQL. Exercise keyboard sign-in,
error recovery, both removals, narrow layouts and accessibility in the browser.

## Left for later

Multiple providers, creating accounts at sign-in and disabling passwords.
