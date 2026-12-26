# N5 Email

[Issue 88](https://github.com/occupysaas/gidora/issues/88) · [Plan](../superpowers/plans/2026-12-26-email.md) · [How to set it up](../email.md)

## Why

People who don't have Gidora open should still hear that something needs them,
and administrators shouldn't have to pass on password links by hand.

## Decisions

- **The SMTP server is set in the environment**, like the sign-in provider. The
  password is never in the database or in a backup of it. The alternative, a
  form for administrators, needs a key to encrypt the password with, and that
  key would have to be in the environment anyway. Administrators can see the
  server and sender, and send themselves a test message.
- **TLS is required.** Port 465 starts with it, other ports switch to it before
  anything is sent. `GIDORA_SMTP_TLS=off` is for a server on the same computer
  or a private network. The password is still never sent without TLS, except to
  the same computer.
- **The account stores a language.** The web app saves the browser's language
  the first time, and later only when the person chooses another one. So a second
  browser in another language doesn't change it. Without one, emails are in
  English, and password links in the language of the administrator who sends them.
- **Texts for emails are in the web app's language files**, so translators find
  everything in one place and the same check covers them.
- **The notification is the queue.** `email_at` says when its email is due. No
  second table can disagree with the first, and what people may see is checked
  again just before sending.
- An email waits one minute. Reading the notification in that time cancels it,
  and an edit that adds a mention doesn't cause a second one.
- **Before sending, the time is cleared.** If Gidora is stopped in the middle, or
  the connection breaks after the whole message was sent, nobody knows whether
  it arrived. Then it isn't sent again: the notification is still in the app.
  After any other failure it is tried again for a day, with growing pauses.
  When the server refuses the address for good, it isn't.
- **Password links aren't queued.** They are sent while the administrator waits,
  so the secret isn't stored and a failure is visible right away. The link stays
  on the page and can be copied as before.
- **Stopping needs no sign-in.** Each account has a secret that can do only this.
  The link opens a page with a button, because scanners open links. Mail
  programs can use the one-click header from RFC 8058.
- An email has the issue's key and summary and who did what. It doesn't have the
  comment's text.

## What changes

New are the package `internal/mail`, a migration, six operations under
`/rest/gidora/1`, a page for administrators, a page to stop emails and a setting
on the account page. The demo's made-up people get no email.

Everything uses Go's own `net/smtp`. It supports only the PLAIN sign-in method.

## Tests

A small SMTP server in the tests checks what arrives. They cover languages,
direction, names with markup or line breaks, retries, refusals, people who lost
access, both ways to stop, and who may send what.

## Left for later

Choosing events and a daily summary ([N6](../paths/n6-notification-settings.md)),
the text of comments, invitations while passwords are turned off, replies by
email, and the OAuth sign-in that some mail providers require.
