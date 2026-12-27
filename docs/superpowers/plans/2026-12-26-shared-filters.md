# Shared filters: implementation plan

**Spec:** [A13](../../designs/a13-shared-filters.md)

**Architecture:** `visible_filters(viewer)` is the only place that decides who sees a filter. All reads in
`internal/filters` go through one function that also leaves out hidden projects and queries.

## Review Focus

1. A query that names a hidden project, issue, person, sprint, level, choice or link, for a reader: no `jql` in
   any of the six answers that contain filters.
2. Hidden and missing look the same: filters, projects, entries.
3. Access that ends: group, role, project, trash, permission scheme, deactivated owner, removed entry.
4. A project with a role, sent back as `project`.
5. `projectId` in a search, for a hidden project with which a visible filter is shared.
6. Administrators: private filters, and shared ones without query and description.
7. Two gifts at once to someone with 499 filters. Deleting a role while a filter is shared with it.
8. Stars of several people, and after losing access.
9. The page: Back with an open dialog, a filter that isn't in the list, no query, long names at 320 pixels, Hebrew.

## Tasks

- [x] **1 Contract.** `api/operations.json`, generated types.
- [x] **2 Tests of the server.** `internal/server/shared_filters_test.go`, the migration in `internal/store/store_test.go`,
  and the older `filters_test.go`, `filter_columns_test.go`, `several_boards_test.go`.
- [x] **3 Storage.** The migration.
- [x] **4 Queries.** `internal/search/readable.go`: `Readable(ctx, tx, user, queries) ([]bool, error)`.
- [x] **5 Filters.** `internal/filters`: `read`, `replaceShares`, `addShare`, `give`, `scope`, `defaults`.
- [x] **6 Boards.** `create` in `internal/boards/manage.go`.
- [x] **7 Mock server** and its examples and tests: `web/mock/filters.ts`.
- [x] **8 Pages.** `web/src/search`, the route, five languages.
- [x] **9 Tests of the pages.** `web/e2e/shared-filters.spec.ts`.
- [x] **10 Documents.** Changelog, known gaps, decisions.
- [x] **11 By hand.** A real server and a browser, in Hebrew and at 320 pixels.
