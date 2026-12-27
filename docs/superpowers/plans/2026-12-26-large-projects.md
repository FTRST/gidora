# Large projects implementation plan

[Design](../../designs/p13-large-projects.md)

- [ ] `scripts/large`: `fill` writes made-up content into an empty database with
  `seed.sql`, always the same. `measure` asks the server as three people and prints the
  median and the slowest time. It fails if one is more than twice its limit.
- [ ] `.github/workflows/large.yml`: weekly and by hand. `scripts/ci-changes.sh`: a change
  of these files runs only the Go checks.
- [ ] Measure before changing anything, find the slow part of each query with
  `auto_explain`, and keep the filled database to compare answers.
- [ ] `internal/server/large_projects_test.go`: `SeesIssue` and `VisibleIssue` agree for every
  person and issue, also after changes of the lead, role, membership and trash; what
  `watcher` finds with each operator, `NOT`, `EMPTY` and `membersOf`; words, long words and
  signs; `getColumnIssues` with 401, 404, 400, pages, hidden issues and sprints; `jit`.
- [ ] The migration `*_large_projects.sql`: the view `level_people`
  and the real cost of the functions that split words.
- [ ] `internal/access/security.go`: `SeesIssue(alias, u, people string) string`.
  `issue_security_sql_test.go`: the search may use it for watchers.
- [ ] `internal/search`: `watchers`, `inSprints`, `wordMatch` and `required` in `sql.go`, the word
  filter in `custom.go`, `personLookup` in `resolve.go`, a plan for each search in `search.go`. `internal/store/store.go`: `jit`.
- [ ] `api/overlay.json`: `getColumnIssues`,
  `GET /rest/gidora/1/project/{projectIdOrKey}/board-issues?status=1&status=2`. Regenerate.
  `internal/boards/boards.go`: `columnIssues`. `internal/issues`: `Place.Statuses`.
- [ ] `web/mock/handlers.ts` and `web/mock/server.test.ts`: the same operation.
- [ ] `web/src/boards/BoardPage.vue`: one list up to 1,000 issues, else a page for each
  column. `BoardCards.vue`: counts of what isn't loaded, and no "Bottom" without the end.
  `board.limit` in the five files of `web/src/locales`.
- [ ] `web/e2e/large-board.spec.ts`: more cards by keyboard, focus, counts, moves next to cards
  that aren't loaded, a failed page, statuses without a column, three languages with axe
  at 320px. `board.spec.ts` and `column-limits.spec.ts` no longer expect the old end.
- [ ] Measure again with the same content and compare the answers of both versions.
- [ ] `CHANGELOG.md`, `docs/known-gaps.md`, `docs/compat/decisions.md`. All allowed checks.

## Review Focus

- Any way in which a faster query finds, counts or orders by an issue that the person
  can't see. The watchers of an issue who can't see it themselves.
- An issue without watchers in `!=`, `NOT IN` and `NOT (…)`, and an empty group.
- An issue without a description in `description !~ word`.
- Words of 128 characters and more, signs only, letters that get longer in lower case.
- Sorting by a field that can be empty, and paging through it.
- An issue in a sprint, in closed ones, in both and in none, with each operator.
- A card that moves into a column before that column's next page has it too.
- A column with many statuses, a board where most issues have no column, and 50 columns.
