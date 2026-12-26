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
short token. Adding issues can't move the boundary. Editing the
boundary issue can move it. If it was deleted, the answer is 400, since an early
end would look like a complete result.

PostgreSQL extracts description text when it stores an issue. This also
covers issues present before the migration.

## Left for later

- Local time zones and the search page (Q3).
