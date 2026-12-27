# A6: Epics and sub-tasks

Issue: [#215](https://github.com/occupysaas/gidora/issues/215), part of [#41](https://github.com/occupysaas/gidora/issues/41)

- **Track:** A, REST API
- **Size:** Large
- **Needs:** [A5](a5-issue-types.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- An issue can have a parent. Epics are above other issues, sub-tasks below.
- See and add them on the issue page, the board and the backlog, and find them with JQL.
- The documented operations for epics.
- A hidden parent or child stays hidden, also in counts.

## Out of scope

- More levels than these three.

## Code areas

- `internal/issues`, `internal/boards`, `internal/search`
- `web/src/issues`, `web/src/boards`

## Operations

From the public API descriptions, by operation ID. If one doesn't fit Gidora, leave it
out and say why in `docs/compat/decisions.md`.

`getHierarchy`, `getEpics`, `getIssuesWithoutEpicForBoardJSIS`, `getBoardIssuesForEpicJSIS`, `removeIssuesFromEpic`, `getIssuesWithoutEpicJSIS`, `getEpic`, `partiallyUpdateEpic`, `moveIssuesToEpic`, `getIssuesForEpicJSIS`, `rankEpics`

## Decisions needed

- What happens to sub-tasks when their parent is moved, closed or deleted.
- How the Jira import uses this later.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a6-epics-subtasks.md`.
3. Work on a branch named `a6-epics-subtasks`. The pull request says `Closes #215`.
