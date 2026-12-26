# F7 Fields with a date and a time

[Issue 146](https://github.com/occupysaas/gidora/issues/146) · [Plan](../superpowers/plans/2026-12-26-date-time-fields.md)

## Why

A release, a meeting or an outage happens at a time, not only on a day. A calendar
date can't say which, and a text field can't be searched or sorted by it.

## Decisions

**One new kind of custom field**, `datetime`, with the published type name. The
published searcher is `datetimerange`. Like the searchers of the other kinds it is
accepted and has no effect, because each kind has one way to search.

**The server stores an instant.** Storing the local time and a zone would keep "9:00 in
Berlin" if the rules of a zone change, but then values couldn't be compared or sorted
without converting each one.

**Milliseconds**, as `created` shows them. Minutes would change imported values. Finer
fractions are cut off, not rounded, so that a time never moves into the next day.

**Text without an offset is refused.** The server can't know whose time was meant. Assuming
UTC would silently store a wrong time for most people. The published format has seconds, so
they are needed too.

**The time zone is the browser's**, as for `created`. Gidora stores no time zone for
people. That belongs to [N7](../paths/n7-quiet-notifications.md), which needs one when no
browser is open. The hint below the editor names the zone and its offset at the entered time.

**The two clock changes.** A time in the hour that is skipped is refused, since it doesn't
exist. Moving it by an hour, as browsers do, would save something nobody entered. In the
hour that repeats, a new value is the first of the two times, and the hint shows its
offset. A changed value keeps the offset it had if that still fits. A switch between the
two would be one more control for one hour a year.

**An untouched value isn't sent.** The editor shows minutes, so sending it would lose the
seconds, or the second of two equal hours. The same holds for a value that was changed and
put back.

**The browser's own control**, `datetime-local`, as for dates. It reports nothing while only
part of it is filled in, so `DateTimeInput` asks for the missing part. Otherwise saving
without a time would clear the field.

**JQL counts as for `created`**: UTC, the same formats and relative dates, exact comparison.
EMPTY works as for every custom field. History operators don't exist for any field.

**The history keeps the value and a text in UTC.** The web app shows the value in the
browser's zone and names the zone, because a line there has no hint. Seconds appear if
there are any. It recognizes such a change by its exact value: other custom fields have
IDs there or nothing.

**An import from Jira brings these fields over** by their published type. They used to be
reported as unsupported. History texts without an offset stay as Jira wrote them.
A project that was imported before keeps the originals, but isn't read again.

## What changes

- A migration adds `custom_values.moment` with its check and index. On two million
  values it took less than a second, and nothing is rewritten.
- `internal/fields`, `internal/issues/custom.go`, `internal/jql`, `internal/search`,
  `internal/jira/fields.go`. The API contract stays as it is, since types are free text.
- `DateTimeInput.vue`, `customFields.ts`, the custom field components, the history and the
  fields page, in five languages, and the mock server.

## Tests

- Formats, offsets and limits. The same moment with another offset is no change. History,
  required fields, the trash, readers and people outside the project.
- JQL just before, at and after a moment, missing values in sorting and paging, relative dates.
- Import of values and history with and without an offset.
- The browser in Berlin and Kolkata: both clock changes, untouched values in both editors, a
  missing time, and the usual checks of width and accessibility.

## Left for later

- A time zone for each person, and dates in JQL that use it.
- Choosing the second of two equal hours in the web app.
- Default values, such as the current time.
