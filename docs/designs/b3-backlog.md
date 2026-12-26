# B3: Backlog

Issue [#12](https://github.com/occupysaas/gidora/issues/12)

## Decisions

New and existing issues start on the board. Creating an issue opens it,
with a link to its board. The same link leads to the backlog when the
issue is there.

Only To Do issues can enter the backlog. Moving leaves status alone.
Changing status returns an issue to the board. Both changes go in one
history entry.

Keep B2's project order. A move keeps its rank unless the caller gives
an anchor. The same transaction changes location, records it and ranks
the issues. Each list reads just its side of that order.

The backlog shares the board's project choice, drag controls and Move
dialog. Load 100 rows at a time on request. Positions refer to loaded
rows, including the bottom position.

## Left for later

- Sprints (B4).
- Live updates when someone else moves an issue.
