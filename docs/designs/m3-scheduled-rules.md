# M3: Rules on a schedule

[Issue 206](https://github.com/occupysaas/gidora/issues/206) · [Plan](../superpowers/plans/2026-12-27-scheduled-rules.md)

## Why

An overdue issue may need a reminder precisely because nothing has happened to it.
An administrator should be able to find those issues with JQL and comment on them each Monday.

## Decisions

**Keep the clock with the rule.** Choose one or more weekdays, all seven for daily,
and a local time in steps of 15 minutes. Start with the maker's time zone and show
the IANA name to project administrators. A later change of owner or account settings
must leave the hour alone. Use the same clock as email summaries. Take the first
occurrence of a repeated time and the first possible moment after a gap.

**Keep the next instant in PostgreSQL.** A timer in each server would miss work or
do it twice. Under M1's project lock, check the due time again, check the person and
actions, select issues and queue them in order. Advance to the first instant after
now in that transaction, even for no matches. Several missed times make one run.
Wait for the rule's pending events before starting another. Skip projects in the trash.

**Use M1's queue.** A query is required. Take the first 100 visible matches in this
project in JQL order, by oldest update then lowest ID if unspecified. Paging through
a changing result could repeat issues. Deleting one event commits with its actions
and log, so a restart only finds unfinished issues. Recheck access and JQL on each
issue. Don't replace skipped issues. Saving a scheduled rule cancels pending work
and starts afresh so a changed rule never acts on the old selection. Turning it off
also clears its next time. Each issue starts its own M1 chain. Comments notify as usual.

**Count consecutive failures per issue.** Waiting ten weeks for a weekly rule to
stop could leave hundreds of failed actions. Keep M1's log per issue. Attach a
limit warning to the last selected issue if there is a 101st. Only show it if the
reader can see all 101 issues, so it gives away no hidden match.

**Try the selection.** Send an empty object to the existing trial operation for a
scheduled rule. Count matches for the caller and show the first five keys. Simulating
actions on every issue would hold the project lock for too long.

## What changes

Extend the rule contract, storage, worker, mock and M2 pages. Use the search
compiler and its ordering. Scheduling takes the project row first, then the same
permissions and screen locks as M1. Each action transaction locks just one issue
through M1. No new route, notification kind or worker.

## Tests

Fixed calendar examples for gaps and repeats. Database checks for visibility, bad
input, order, limits, lost rights, simultaneous workers, restart and chains. Browser
checks for editing, trying, enabling, languages, keyboard access and narrow screens.

## Left for later

Several times a day, holiday calendars and messages (M4).
