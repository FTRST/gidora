# N8 More for email

[Issue 151](https://github.com/occupysaas/gidora/issues/151) · [How to set it up](../email.md)

## Why

An email that only says that someone commented sends people to Gidora to learn
what was said. A server without passwords has nothing to send to a new person.
And some mail providers no longer take a password.

## Decisions

### The text of comments

- **One setting for the whole server, off at first**, on the Email page for
  administrators. Email leaves the server, and a comment may not be meant for a
  mailbox.
- With it on, an email about a new comment, or about a mention in one, has the
  comment's text under the line that says who did what. It is plain text with its
  paragraphs and line breaks. A mention shows the saved name. A picture or
  anything else that isn't text becomes a short note in the reader's language.
  A line between paragraphs is left out, because it has nothing to read.
- A single email has up to 2,000 characters of it, a summary up to 200 for each
  comment. What is cut ends with a mark.
- **The text is read when the email is written**, with the checks of today: the
  reader must still see the issue and the comment. So an edit within the minute
  that an email waits is what gets sent, and a deleted comment sends nothing.
- The text keeps its own direction, because its language is the writer's.

### Invitations while passwords are off

- Adding a person then gives no password link, because the account is all they
  need. **Send by email** now works there too. The email says who added them and
  has a button to the sign-in page.
- It has no secret, so it can be sent again, and nothing has to be stored.
- An operation of our own sends it for one account. It is for administrators,
  and refuses while passwords are on: then the password link is the invitation.
- Its language is the person's, or the administrator's while they have none, as
  for password links.

### OAuth for the mail server

- **The long-lived secret stays in the environment**, as the password does. The
  access token is only in memory. Each server asks the provider's token endpoint
  for its own, renews it shortly before it ends, and asks again once if the mail
  server refuses it. Nothing about OAuth is in the database or in a backup of it.
- **Two ways to get a token**, both from RFC 6749: with the client's ID and
  secret alone, or with a refresh token that the mailbox's owner got once
  elsewhere. When the endpoint answers a refresh with a new refresh token,
  Gidora uses it for as long as the server runs and logs once, without it, that
  the one in the environment is out of date: it cannot store it.
- `golang.org/x/oauth2`, which Gidora has already, does both.
- **Signing in to the mail server** uses OAUTHBEARER from RFC 7628, and only
  when the server offers it. XOAUTH2 is not built: it is in no RFC, Google's and
  Microsoft's public developer documentation describe it, and CLEAN_ROOM.md
  doesn't list those, so that part needs the maintainer's agreement.
- A token follows the rule for the password: never without TLS, except to the
  same computer. Secrets and tokens are never logged.
- **Settings:** `GIDORA_SMTP_OAUTH_TOKEN_URL`, `GIDORA_SMTP_OAUTH_CLIENT_ID`,
  `GIDORA_SMTP_OAUTH_CLIENT_SECRET`, `GIDORA_SMTP_OAUTH_SCOPES` and, for the
  second way, `GIDORA_SMTP_OAUTH_REFRESH_TOKEN`. `GIDORA_SMTP_USERNAME` stays the
  mailbox. With a password as well, Gidora doesn't start.
- When the token endpoint can't be reached or refuses (a bad secret, a revoked
  refresh token), emails wait as they do when the mail server can't, and the log
  says why without secrets. The test message shows an administrator what the
  endpoint said.

## What changes

A table with one row for the setting, and `PUT /rest/gidora/1/email` to change it.
One operation for the invitation. `internal/mail` gets the two ways to sign in.
The Email page shows the setting and how Gidora signs in. The People page offers
**Send by email** while passwords are off. `docs/email.md` says how to set it up.

## Tests

The mail server in the tests learns both ways to sign in, and a made-up token
endpoint gives tokens. Check both ways to get one, that it is used again, renewed
in time and after a refusal, and an endpoint that fails or refuses. For comments:
the setting off and on, a limited comment, a hidden issue, an edit and a deletion
within the minute, long texts, both directions, and a summary. For invitations:
passwords on and off, no mail server, and someone who isn't an administrator.

## Left for later

Answering by email. A page where an administrator lets Gidora use a mailbox, with
a refresh token that is stored. The text of descriptions.
