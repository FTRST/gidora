# N3 Notifications in the app

[Issue 86](https://github.com/occupysaas/gidora/issues/86) · [Plan](../superpowers/plans/2026-12-26-notification-list.md)

## Why

People need to notice assignments and changes to watched issues without
losing their place or hearing an announcement every minute.

## Decisions

- Ask N2 for the unread count on sign-in, every minute while visible and
  when returning to the tab. Wait for the answer before scheduling again.
  Double the delay on failure up to eight minutes. Forget the count at
  sign-out. WebSockets and server-sent events would add long-lived
  connections and reconnect logic for news that can wait a minute.
- A bell links to /notifications. A page gives keyboards and phones room
  to move through a long list without managing a popover. Tighten header
  spacing on small screens. Count events, including those in groups.
  Show 99+ at the API limit. Keep the number in the link name, outside
  live regions.
- Keep the unread filter in the address. Join adjacent unread events by
  issue key across cursor pages. Show every actor, change and time. Read
  events stand alone. Link to the newest comment in a group if present.
  Load comment pages until the existing anchor can be reached.
- Mark the loaded group with one PUT per event. Stop on failure and offer
  a reload because earlier writes may have succeeded. Mark all uses the
  first visible event as its inclusive boundary, even with more pages.
  Ask for a fresh count after loads and writes instead of estimating it.
- While the list is open, check the first event when the count could
  include unseen events. The count alone can stay at 100 or hide an
  arrival behind a read in another tab. Float a refresh button
  at the bottom so the list stays still until the reader asks.

## What changes

Use the four [N2](n2-notification-events.md) operations, the existing
session and the shared controls. Add the bell, page and five translations.

## Tests

Cover grouping across pages, toggling, comment links, failures, count
updates, tab visibility, arrivals during marking, narrow screens and axe.

## Left for later

Preferences, mentions, email and device alerts. Other tabs' read changes
take effect in the list when it is reloaded.
