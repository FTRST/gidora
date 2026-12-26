# N7 Daily summary, quiet hours and settings for a project

[Issue 150](https://github.com/occupysaas/gidora/issues/150) · [Plan](../superpowers/plans/2026-12-26-quiet-notifications.md) · [Email](../email.md)

## Why

One email for each event is too much for some people and comes at the wrong time
for others. And someone may want to hear everything about one project and little
about the rest.

## Decision 1: the time zone belongs to the account

It is an IANA name such as `Europe/Berlin`, and UTC until the person chooses.
The account page suggests the browser's zone and takes it with one click, but
never changes it by itself. Taking the browser's zone silently would move
someone's quiet hours when they travel or use another computer.

Go computes every time, with the time zones that are part of the program.
PostgreSQL only compares moments and never sees the name. So two copies of the
rules can't disagree, only Go has to know a name, and the calculation can be
tested without a database.

In the published API, `timeZone` shows the chosen zone to the person and to
server administrators, like the email address. Others get `UTC`, as before. A
zone says roughly where someone is. The app keeps showing times in the zone of
the browser, and JQL stays in UTC.

## Decision 2: at once or once a day

"At once" is the usual choice and works as before. "Once a day" has a time, on a
full or half hour. In the app everything still arrives at once.

The summary has everything unread that would have been sent, by project and
issue, with the newest last. It shows the newest 50 events and counts the rest.
It is built just before it is sent, with one query that has every check of a
single email: access to the issue and the comment, unread, kind not turned off,
account active, emails on. The count of the rest uses the same query. So a
summary says nothing about an issue that someone can't see any more, not even
that something is missing. Nothing to say means no email. If only one event is left, it
is written like a single email.

## Decision 3: quiet hours

They have a start, an end and the days on which they start. They can go past
midnight. Emails wait until the end. What waited comes in one summary, also for
people who get their emails at once. If the time of the daily summary is in the
quiet hours, it comes at their end.

Different hours for each day were left out: one row of days is enough for
"at night" and "during the night before work days". The start and the end must
differ, so there is always a time when emails can go out.

**Clock changes.** Times are turned into moments first and only then compared.
A time that is skipped counts as the moment of the jump. Of a time that comes
twice, the first counts, except for the end of quiet hours. There the second
counts, so the clock never shows a quiet hour while emails go out.

## Decision 4: the notification stays the queue

There is no table of summaries. When an email is due, the sender locks the
person and decides:

- **Not yet:** everything of theirs that is due gets the new time in `email_at`,
  and `email_held_until` remembers that it waits for a promised time.
- **Now:** it clears `email_at`, as before, for one notification or for all that
  wait, and then sends.

The alternative, computing the time when something happens, would need a new
calculation for everything after each change of settings.

What stays the same: with several servers each email has one sender. After a
crash or a broken connection in the middle, nobody knows whether the message
arrived, and it isn't sent again. After other failures all of it is tried again
with growing pauses.

- **One summary a day.** `email_summary_at` is set together with clearing the
  times. The next daily summary is on a later day in the person's zone. If
  sending fails or there was nothing to say, it gets the value from before.
- **How long.** Emails are tried for a day. That day used to start when something
  happened. For what waited it starts at the promised time, or else a daily
  summary would be too old when it is due. If it was already tried, more quiet
  hours don't extend it. As before, emails are dropped if Gidora itself doesn't
  run for a day after they were due.
- **Changing the settings** makes what waits due within a minute. The sender then
  decides again with the new settings. Nothing is sent by the change itself, so
  nothing is lost or sent twice. Someone who changes from daily to at once
  gets what waited as one summary, even if they had one that day: they asked for it.

## Decision 5: settings for a project

For each kind of event there is "as in general" and the three general choices.
Only differences are stored. The project's choice wins over the general one,
both when something happens and just before an email is sent. The list in the app
keeps what it has. The switch that stops all emails wins over everything.

People see and change only the projects that they can see. If they lose access,
the choices stay, have no effect and aren't shown, not even that there are some.
When they come back, the choices count again: someone who silenced a project
wouldn't expect noise after a short absence. They go away with the project.

## Decision 6: stopping

Every email has the same link and header as before. It turns off all emails about
notifications, so also the summary, and the page behind it says so. The other
settings stay for when emails are turned on again.

## What changes

- **Database:** six columns of `users`, one of `notifications`, a table for projects.
- **API:** `/rest/gidora/1/email-schedule` and `/rest/gidora/1/notification-settings/project`.
- **Server:** `internal/notifications`, summaries in `internal/mail`, `timeZone` of people.
- **Web:** "When emails arrive" (only if the server can send email) and "Single
  projects" on the account page.

## Tests

The times: zones east and west, both clock changes, midnight, days, a summary
inside quiet hours, one a day. The server, with a clock that tests set: daily,
quiet, lost access, limited comments, two senders, failures, changed settings,
each kind for a project, stopping, and who sees the zone. In the browser:
the settings by keyboard, and three languages with axe at 320 pixels.

## Left for later

Quiet hours of whole days or different ones for each day, a weekly summary, times
in the summary, and choosing the zone for how the app shows dates.
