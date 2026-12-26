# Manage sprints implementation plan

Goal: a team can look back at its sprints, order the next ones and keep old finished
work out of the backlog. See [B5](../../designs/b5-manage-sprints.md).

Test suites run in GitHub Actions only.

## Tasks

- [x] **Contract.** `api/operations.json`: `swapSprint`. `api/overlay.json`:
  `getClosedSprints` (`GET /rest/gidora/1/project/{projectIdOrKey}/closed-sprints`),
  `getBacklogSettings` and `setBacklogSettings` (`.../backlog-settings`), with
  `ClosedSprint {sprint, counts}`, `ClosedSprints` (a page) and
  `BacklogSettings {withoutFinished}`. Generate the types.
- [x] **Server tests**, `internal/server/manage_sprints_test.go`, see below.
- [x] **Migration** `internal/store/migrations/*_manage_sprints.sql`: `sprints.position
  bigint` and `projects.backlog_without_finished boolean NOT NULL DEFAULT false`.
- [x] **`internal/issues`**: `SprintOrder`, the SQL that sorts sprints. `leftOut`
  replaces `finishedEarlier`. `location()` is empty for an issue on neither page.
- [x] **`internal/boards/sprints.go`**: the order, `swapSprint`, the check when
  deleting and the counts of closed sprints. `internal/boards/closed.go`: the page of
  closed sprints and the settings.
- [x] **`internal/search/sql.go`**: `ORDER BY sprint` follows the order.
- [x] **Mock server** with the same rules, and examples in `server.test.ts`.
- [x] **Web**: `ClosedSprintsPage.vue`, `ClosedSprintIssues.vue`, the switch, the
  buttons, the dialog, the issue page and five languages.
- [x] **Browser tests**, `web/e2e/manage-sprints.spec.ts`.
- [x] Decisions, known gaps, changelog.

## Test assertions

- Hidden and missing sprints and projects give the same 404. A viewer gets 403.
- A, B, C: swapping A and C gives C, B, A, and a new D comes last. Swapping back
  restores the order. An active, closed, foreign or missing partner is refused.
- Swaps at the same time lose no sprint and give no two the same position.
- Closed sprints come newest first with the numbers from when they closed, also after
  an issue is reopened. A hidden issue counts only for those who see it.
- A member renames a closed sprint and gets 403 for deleting it. An administrator
  deletes it, and its finished issue is in the backlog again.
- With the switch on, finished issues leave the backlog, `inBacklog` and `listed` are
  false, and no history is written. Reopening or switching back returns them.
  Without sprints the switch changes nothing.

## Review Focus

1. A sprint that closes or starts between reading it and deleting or swapping it.
2. Numbers that give away an issue behind a security level.
3. A swap with itself, with text, with null and with a sprint of another project.
4. A project's former key, and a project someone loses access to with the page open.
5. Finished statuses other than Done, and a status whose category changes.
6. Names of 255 characters without spaces at 320 pixels, in Hebrew.
7. The focus after moving a sprint to the first or last place, where a button goes away.
