# N6 Settings for notifications

[Issue 89](https://github.com/occupysaas/gidora/issues/89) · [Plan](../superpowers/plans/2026-12-26-notification-settings.md)

## Why

Someone who watches many issues may want to know when they are needed without an
email for every status change.

## Decisions

- **One choice for each kind of event:** in the app and by email, only in the app,
  or not at all. Two check boxes for each would also allow email without the app,
  but then nothing in the app would say what was sent, and a lost email would be
  gone. One list for each event is also shorter to read and to use by keyboard.
- **Everything is on** until someone changes it, as before. Only differences are
  stored, so a kind that is added later is on for everyone.
- **Turning an event off reveals the next one.** A change that assigns an issue and
  mentions the same person counts as an assignment. If they turned those off, they
  hear about the mention.
- Turning an event off applies to what happens from then on. The list keeps what it
  has. Choosing “only in the app” also holds back emails that haven't been sent.
- The switch for all emails stays, because the link in every email uses it. It
  wins over these choices and doesn't change them.
- On a server without email the choice is on or off, and a saved “only in the app”
  is kept.
- Watching isn't affected. Someone can watch an issue and hear nothing.

## What changes

A table, two operations under `/rest/gidora/1` and a form on the account page.

## Tests

Check the defaults, each choice, an event that hides another, an edit that adds a
mention, unsent emails, wrong values and values that a client leaves out.

## Left for later

Settings for a project, a daily summary, and quiet hours.
