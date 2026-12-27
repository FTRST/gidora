# A25 Board operations and quick filters

[Issue 234](https://github.com/occupysaas/gidora/issues/234) · [Plan](../superpowers/plans/2026-12-27-board-operations.md)

## Why

A team can name useful searches once. Each reader can narrow a board or the
backlog and send a link without changing anyone else's view.

## Decisions

Project administrators manage up to 20 quick filters per board. Use the same
project lock and query check as board settings. Lock the project and permission
scheme before writing filters. A move changes positions alone so even a broken
query can move. Log changes without the query or description.

Keep IDs in the address. Resolve names together as in shared filters, and AND
the parsed trees before paging. Filtering just loaded cards could miss every
match on a long board. Use the reader for permissions and currentUser().
Hide unreadable queries and flag them without naming private values. Leave
the other buttons usable. Show loaded matches alongside the whole column
count. Limits and estimates still refer to the whole board. Rank beside the
visible neighbour. This branch has no separate search box, lanes or epic
selector. Put the buttons below the selectors it has.

S12 gives all boards the same backlog and sprints. Let the board selector
choose the quick filters there too. Apply the permanent query to board cards
and the new board sprint operation, leaving the project backlog unchanged.
Reuse the card lists' conditions for exact counts and the existing move
transaction for the boardless backlog operation. It locks the project, schemes,
groups and roles through access.Require, then the workflow and statuses.
Write locations in issue ID order and keep the requested order for ranking.

Remember which saved filter a new board copied until the board query changes
or the filter goes away. Matching by text could link unrelated private work.
Check both objects for visibility. Take a key share lock on the saved filter
after the project permissions check so deletion cannot race the copy. Never infer a source for old boards.

Return the one project and only reports and features the app has. Refuse
feature switches because a sprint or backlog is real project data and the
app has no per-board switch.

## What changes

New tables, public reads and backlog move, Gidora writes, board settings,
board and backlog buttons, mock and translations.

## Tests

Check visibility, invalid and stale queries, order, paging, counts, moves,
source filters, link reloads, keyboard use and narrow pages in both directions.

## Left for later

Live updates, multiple projects per board and switches for individual features.
