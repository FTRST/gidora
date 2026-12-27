# S12 Several boards for a project

[Issue 139](https://github.com/occupysaas/gidora/issues/139) · [Plan](../superpowers/plans/2026-12-26-several-boards.md)

## Why

A team wants a board for its bugs next to the one for everything, with other columns.
Until now a project had exactly one board.

## Decisions

**Nothing changes for a project that doesn't add a board.** Boards get a table of their own.
Each present board moves there with its ID and columns. A trigger adds the first board with each
new project, so creating, importing, the demo and SQL scripts all get one. The alternative,
keeping the first board on the project and only the others in a table, would need two ways to
do everything and couldn't delete the first one.

**The first board is the one with the lowest ID.** `/board?project=KEY` opens it, as before.
Any other has `/board?project=KEY&board=ID`. The key stays in the address because the page, its links
and its permissions depend on the project. An address with only `board` is completed. A board
that is gone, or belongs to another project, says so and doesn't silently open another one.

**The first board is named after its project** until someone gives it a name. So renaming a
project still renames its board. Names can repeat, like those of projects.

**Sprints and the backlog belong to the project.** All its boards show the same active sprint, each
through its own filter. The alternative, sprints for each board, would let an issue be in two
active sprints, which the rest of Gidora and the `sprint` field rule out. Operations that name a
board's sprints or backlog answer with those of its project, without the filter.

**`originBoardId` is the board on which a sprint was created.** It is stored, so it doesn't change when
boards are added. Sprints from before, and those whose board was deleted, have the first
board of the project. The published description says only that a new sprint needs one.

**A filter is a copy of a query, not a reference to a saved filter.** Only its owner can change
a saved filter. With a reference the owner could change or delete what others see without
knowing it, and the board would have to say whose filter it is. So `createBoard` takes the ID of one of
the filters whose query the caller can read ([A13](a13-shared-filters.md)) and copies its query. `getConfiguration` leaves out `filter`, and `filterId`
in `getAllBoards` still matches nothing.

**The query runs with the rights of the person who looks.** `currentUser()` is that person too. It
can name something that this person can't see, or that was deleted since. Then the board shows no
cards, and one message for all such cases that names nothing. Leaving that part of the query out
instead would show cards that don't belong on the board. The text of the query can contain names that not
everyone may know, so only people who can change the board get it.

**`membersOf()` and an order can't be in a filter.** Only server administrators can use the
function, so the board would work for nobody else. Cards are ordered by rank. Saving checks the
rest of the query with the rights of the person who saves.

**A board without a filter asks the same queries as before.** With one, the condition comes from the
search, in the same kind of transaction: read only, five seconds at most, and planned for its own
values. It narrows cards, counts, estimates, `getColumnIssues` and `transitionIssueIds`.
Reading a page of cards ends the transaction before people and custom fields are loaded, because a
second connection inside one could lock up the pool.

**A filter that fails doesn't fail the settings.** `getBoardColumns` answers with `filter`: `works`,
`unknown` or `slow`, and without counts for the last two. Otherwise nobody could repair the columns of such a board. The
operations for cards give 400 with `errors.filter`, or 503 after five seconds.

**A card that no longer fits leaves the board.** After a change of status the page asks
`getColumnIssues` for this one issue. If the answer is empty, it takes the card away and says why. The web
app can't decide this itself, because it may not know the query. Moving a card ranks it
beside the neighbour that is shown. Issues that the filter hides between two cards keep their places.

**Creating an issue on a filtered board guesses nothing.** `type = Bug OR priority = High` has no single
answer. The new issue appears on the board if it fits.

**Who:** `ADMINISTER_PROJECTS`, as for columns. The last board can't be deleted, which gives 403 as
published. Deleting a board removes its name, columns and filter, and changes no issue. A project has at
most 50 boards.

**Types.** `createBoard` takes `kanban` and `scrum`, but the project's sprints still decide which of the two a
board is. Others, and a board for a person instead of a project, give 400.

**The web app remembers the last board** next to the last project.

**Locks:** every change of boards locks the project first (`access.Require`) and a board after that.
Nothing else locks boards.

## What changes

- A migration: `boards`, `sprints.board_id`, and the trigger. `projects.board_id` and `board_columns` go.
- `internal/boards/manage.go`: `createBoard`, `deleteBoard`, and our own `getProjectBoards`,
  `createProjectBoard` and `updateBoard`.
- `boardId` for `getBoardColumns`, `setBoardColumns` and `getColumnIssues`. Without it they mean the first board.
- `internal/search/filter.go`: a query as a condition for other lists.
- Web: a choice of boards next to the project, and a page "Boards" at `/projects/KEY/boards`.

## Tests

- Server: the migration, privacy, permissions, bad input, the last board, two deletions at once, sprints
  after their board is gone, a filter with each kind of hidden or deleted name, counts, pages and
  estimates of a filtered board, keys, trash and permanent deletion.
- Browser: old and new addresses, creating, renaming, deleting, a card that leaves, a broken filter, the
  usual checks of width and accessibility.

## Left for later

- Boards over several projects, and sprints for one board only.
- [The remaining operations for boards](../paths/a25-board-operations.md).
- The page of an issue links to the first board, whose filter may leave the issue out.
- Completing a sprint counts all its issues, also those that the board's filter hides.
