# Several boards for a project: implementation plan

**Spec:** [S12](../../designs/s12-several-boards.md)

**Architecture:** a table `boards` replaces two columns of `projects`. `search.Filtered` turns the query of a
board into a condition that `internal/boards` and `issues.ProjectPage` add to their own queries.

## Review Focus

1. A filter that names a hidden project, sprint, level, person or choice, for someone who can't see
   it: no name in any answer, and no difference between hidden and missing.
2. The text of a filter for someone who can't change the board.
3. A board ID of another project in `boardId`, or one that is deleted while its page is open.
4. Two people who delete the last two boards at once.
5. Argument numbers of the condition in each query, with and without a sprint and an issue.
6. A second connection inside the transaction of a filter.
7. The migration with projects in the trash, saved columns and sprints. IDs must not start again.
8. Sprints after their board was deleted. Permanent deletion of a project with both.
9. Cards that leave: on a small and a large board, with queued moves, and when the question fails.
10. Older pages and tests that ask without `boardId`.
11. Long names at 320 pixels, and Latin queries in Hebrew.

## Tasks

- [x] **1 Tests of the server.** `internal/server/several_boards_test.go`, and `TestBoardsMigration` in
  `internal/store/store_test.go`.
- [x] **2 Storage.** The migration.
- [x] **3 Contract.** `api/overlay.json`: `ProjectBoard {id, name, jql}`, `ProjectBoards {values}`,
  `ProjectBoardChange {name?, jql?}`, three operations, `boardId` for three others, `issueId` for
  `getColumnIssues`, `filter` in `BoardColumns`.
- [x] **4 The condition.** `internal/search/filter.go`:
  `Filtered(ctx, pool, user, query, func(metadata.Querier, *Filter) error) error`, `(*Filter).After(used int) (string, []any, error)`,
  `CheckFilter(ctx, tx, viewer, query) (problem string, err error)`, `BadFilter`, `TimedOut`.
- [x] **5 Reading.** `internal/issues`: `ProjectPage` returns a `Page`, `Place` gets `Issue` and `Filter`.
  `internal/boards`: boards from the table, `boardId`, filtered counts, estimates and pages.
- [x] **6 Managing.** `internal/boards/manage.go`.
- [x] **7 Sprints.** `board_id` in `createSprint`, `ReadSprints` with the first board as the default.
- [x] **8 Mock server** and its examples and tests.
- [x] **9 Tests of the pages.** `web/e2e/several-boards.spec.ts`.
- [x] **10 Pages.** `BoardPage.vue`, `BoardCards.vue`, `moves.ts`, `ColumnsPage.vue`, `BoardsPage.vue`,
  `BoardDialog.vue`, the route, five languages.
- [x] **11 Documents.** Changelog, known gaps, decisions.
- [x] **12 By hand.** A real server and a browser, in Hebrew and at 320 pixels.
