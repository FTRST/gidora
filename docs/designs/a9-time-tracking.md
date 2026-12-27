# A9 Log work and track time

[Issue 218](https://github.com/occupysaas/gidora/issues/218) · [Plan](../superpowers/plans/2026-12-27-time-tracking.md)

## Why

Teams need to compare their plan with the work they can see. Even a sort
order or a change in history could disclose private work.

## Decisions

- Store whole seconds. Use weeks of five eight-hour days and minutes for
  bare numbers. Changing the scale would change the meaning of old input.
- Keep the two estimates on the issue. Use the ordinary edit permission and
  screens. Work has separate permissions, copied from comment grants so
  existing schemes keep their division between authors and moderators.
- Lock through writable, including groups, before changing a worklog. The
  issue lock serializes adjustments. Auto uses the difference in seconds,
  leave keeps the estimate, new replaces it and manual applies a chosen
  difference. Stop at zero. Remaining is a shared plan even for private work.
- Reuse comment limits and document checks. Sum at read time with the same
  predicate in search. A cached total would go stale when membership changes.
  Record public deltas only, never a running total that includes private work.
  Skip history for restricted changes. Keep deletion markers with the same
  audience and no body so clients can synchronize without seeing private IDs.
- Put work beside comments. Keep the same unit letters in every language
  so copied values still work.

## What changes

Add the storage, grants, API, history, search fields and columns. Add the
forms and activity list to the issue page and support them in the mock.

## Tests

Check access before and after membership changes, adjustments, search,
history, sync, keyboard use, width and accessibility.

## Left for later

Providers, properties, bulk moves and deletion, import and sprint totals.

## Sync and events

A write takes shared advisory lock 712408 after the issue and workflow,
just before assigning the change time. A sync read takes only the exclusive
side of that lock before its snapshot. Otherwise an earlier timestamp could
commit after a later one had advanced the reader’s cursor. Keep all entries
in a millisecond together. Reuse the last timestamp on the next sync.

Queue worklog IDs. Like comments, live entries are read as the webhook
owner at delivery. Deletion sends only the ID. Do not start automation
or send notifications for worklog changes.
