# Q2: Search API

Issue: [#15](https://github.com/occupysaas/gidora/issues/15)

## Decisions

GET and POST search share one query. Count uses the same filter and gives
an exact answer. Parse returns the tree for each query.

Resolve names in a read-only snapshot. Check project access outside the
whole expression, including for count and the previous page's last issue.
Only fixed columns and operators go into SQL. Values are parameters.

A signed token identifies the last issue and fixes the clock for relative
dates. Read its sort values again so even a long description fits in a
short token. Adding issues can't move the boundary. Editing or deleting
the boundary issue can change the remaining results.

PostgreSQL extracts description text when it stores an issue. This also
covers issues present before the migration.

## Left for later

- Display names when there is a shared rule for who can see whom.
- Local time zones and the search page (Q3).
