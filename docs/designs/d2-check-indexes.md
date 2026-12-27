# D2: Check that indexes are used

Issue [#295](https://github.com/occupysaas/gidora/issues/295) · [Plan](../superpowers/plans/2026-12-27-check-indexes.md)

## Why

A query that reads a whole table is fast with little data and slow later.
PostgreSQL also reads a whole table for every deleted row if a link that
points to it has no index.

## How I looked

`scripts/large` filled a database with 126,000 issues, 378,000 comments and
970,000 values of custom fields. I added 200,000 work logs. While I opened 50
pages and ran `scripts/large measure`, PostgreSQL recorded the plan of each
query over 15 ms (`auto_explain`), and I read those that read a whole table.
A query on `pg_constraint` listed the links without an index.

## What changes

Times are from one computer, with the data in memory.

| Finding | Change | Before | After |
| --- | --- | --- | --- |
| Deleting an issue read all work logs, notifications and stored files. | Indexes that also hold deleted work logs, and that hold all notifications about a comment | 2.2 s for 200 issues | 0.07 s |
| The list of notifications checked all of a person's before it took 50. | Check them one by one, newest first | 180 ms, 1.5 s at first | 7 ms |
| So did the number of unread ones, which every page shows. | The same | 52 ms | 4 ms |
| `reporter = currentUser()` read all issues. | An index on the reporter | 35 ms | 10 ms |
| The list of file sizes read all files once per project. | Read them once | not timed alone | 15 ms |

A new test fails if a link between tables has no index and no reason in
`internal/store/indexes_test.go`. Most of those without one point to accounts,
which are never deleted, or are in small tables of settings.

## What stays

- An index for `watcher = currentUser()` saved 25 of 165 ms, because the
  search still reads all issues. It isn't worth slowing down each new watcher.
- Letting PostgreSQL reorder more joins (`join_collapse_limit`) changed nothing.
- Sums on a board and replacing the status of many issues need all their rows.
- I removed only indexes that a new one covers. Others unused in this trial serve
  pages and APIs that it didn't open.

## Upgrades

All missing migrations run in one transaction while the server starts, so
nobody can use Gidora meanwhile. This one took under 0.4 s with the data
above. Building an index stops writes to its table, but not reads.

## Left for later

Text search is D3.
