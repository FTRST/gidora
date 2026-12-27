# D2 plan: Check that indexes are used

Design: [D2](../../designs/d2-check-indexes.md)

1. Fill a database with `scripts/large`, record slow plans and list links without
   an index.
2. Migration `0101_indexes.sql`: replace `worklogs_issue` and
   `notifications_edited`, add indexes for stored files and the reporter.
3. `internal/store/indexes_test.go`: each link has an index or a reason.
4. `internal/notifications`: check visibility in a subquery, so that a page or a
   count stops early. The existing tests on access cover it.
5. `internal/attachments/limits.go`: add up the files of all projects at once.
6. Compare the answers of the old and new version for three people, then time
   both on the same database.
