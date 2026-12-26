# S11 Limits for board columns

[Issue 138](https://github.com/occupysaas/gidora/issues/138) · [Plan](../superpowers/plans/2026-12-26-column-limits.md)

## Why

Teams want to spot work piling up or running out while still being able to move a card.

## Decisions

Project administrators can save either or both limits with a column. Use whole
numbers up to 1,000,000, high enough for large boards and short enough to read.
The minimum starts at zero, the maximum at one. Equality is allowed. Blank
fields remove limits. Saving replaces the whole choice, so older clients that
omit limits clear them too. Compare both values in S6's locked check of
`seen`. Counts change independently and never cause a conflict.

Keep the existing project JSON. Old choices have neither field. Automatic
columns follow the workflow and have nowhere to store a limit. Saving even
just a limit fixes the columns in place. Reset removes the choice and its limits.

Count only cards the reader can see, including subtasks. Two people may disagree
about a warning. A shared count or even a shared warning could reveal private
work. Use the active sprint when sprints exist and otherwise leave out the
backlog. Ignore any display filters.

The published configuration already has min and max. Use issueCount when any
limit is set and none otherwise. Its schema and the card page are closed.
Our columns read already has the workflow statuses. Return visible board counts
by status there too, in one grouped query. The board can use that one read in
place of configuration and the global status list. For a board over 1,000 cards,
keep the difference between the totals and the loaded cards. Add it to the
live card counts so moves and rollbacks work without another request.

## What changes

Two optional number fields per column. The heading gives the count and bounds
in words and says when the count is low or high. No live announcements for
limits, notifications or restrictions on moves. No migration.

## Tests

Check permissions, bad numbers, older choices, stale limits, private issues,
backlog and sprint membership. Check editing, moving both ways, paging,
phone width and accessibility in the browser.

## Left for later

Automatic columns could keep limits separately by status ID if teams need them
to follow workflow changes. Like the cards, totals can go stale when someone
else changes the board during or after loading.
