# B4 Sprints

[Issue 13](https://github.com/occupysaas/gidora/issues/13) · [Plan](../superpowers/plans/2026-12-26-sprints.md)

## Why

Many teams plan their work in periods of a week or two. They need to choose the
issues for the next one, see only those on the board, and decide what happens to
the rest when it ends. Teams that don't work this way should notice nothing.

## Where an issue is

| | Board without sprints | Board with sprints |
| --- | --- | --- |
| The board shows | what isn't in the backlog | the issues of the active sprint |
| The backlog page shows | the backlog | the active and future sprints, and the backlog below them |
| The backlog holds | To Do issues that someone moved there | every issue that isn't in an active or future sprint, unless a closed sprint finished it |

A board has sprints as soon as one exists, whatever its state.

An issue stores two things: `in_backlog`, as before, and `sprint_id`, the active
or future sprint it is in. The database refuses both at once. `sprint_issues`
stores which issues a sprint had when it closed and which of them were finished.

**Creating the first sprint moves nothing.** All issues that were on the board now
fall under the rule for the backlog, whatever their status, so each is still on
one page. Deleting the last sprint puts every issue back where `in_backlog`
says. The alternative was to rewrite all issues when the first sprint is created. That
would fill every history and couldn't be undone.

**A finished issue leaves the backlog only if a closed sprint finished it.** This
is worked out when reading. If such an issue is reopened, by a person or because
an administrator changed the category of its status, it is in the backlog again.
Storing it would need every one of these places to remember it.

With sprints the backlog takes issues in any status, because work that is in
progress when a sprint ends has to go somewhere. `in_backlog` then only remembers
whether the issue is in a To Do status, for a board that loses its last sprint.

New issues start in the backlog of a board with sprints.

## Decisions

**One active sprint for each board.** One team has one board and one current
sprint. With several, the board would need a way to choose between them. A unique
index guards it, and the server answers 400 with the reason.

**Starting** needs a start and an end, as documented. The web app starts now and
suggests two weeks, or the planned end if that is still to come.

**Completing** happens in one transaction that holds the project's lock, like
every change to an issue. Finished means a status in the Done category. Those
issues stay with the closed sprint. API clients that set the state to closed send
the others to the backlog, as documented. The dialog can also choose a future
sprint. It shows how many issues are finished and how many aren't, and sends both
numbers back. If they are no longer right, the server answers 409 and the dialog
shows the new ones. This needs two operations of our own: `getSprintCounts` and
`completeSprint`. Moving the issues first with the documented operation would
take several requests that could fail in between.

**Closed sprints** keep their name and goal editable, as documented. They can't be
reopened or take issues. Listing the issues of one gives all that were in it when
it closed.

**Deleting** works in every state, as documented. Issues of an active or future
sprint go to the backlog. Those that a deleted closed sprint had finished are
in the backlog again, unless another closed sprint finished them too.

**The move to the board** (`moveIssuesToBoard`) puts issues in the active sprint.
Without one it answers 400.

**The type of a board** is `scrum` if it has sprints and `kanban` if not. Clients
use it to decide whether to ask for sprints, and so does the web app.

**Permission.** `MANAGE_SPRINTS_PERMISSION`, the documented key, allows creating,
editing, starting, completing and deleting. Roles that had `SCHEDULE_ISSUES` get
it. Moving issues between sprints needs `SCHEDULE_ISSUES`, as before.

**Issues** have the documented fields `sprint` and `closedSprints`. A change of the
sprint is in the history as `sprint`, with its ID and name. On a board with
sprints, moving to or from the backlog isn't also recorded as a location. Nobody
is notified.

**Searching.** `sprint` takes a name or ID, and `openSprints()`,
`closedSprints()` and `futureSprints()` with IN. It matches the sprint an issue is
in and the closed ones it was in. Open means active, as documented. Several
sprints can have one name, and then all of them match.

**Order.** Sprints are listed closed, active, future, and then by ID. Swapping them
isn't offered, because a future sprint can be renamed or given other dates.

## What changes

- A migration with `sprints`, `sprint_issues`, `issues.sprint_id` and the grants.
- `internal/boards/sprints.go` for the operations, `internal/issues/sprints.go`
  for the place of an issue and its fields.
- The backlog page has one section for each sprint. Each loads 100 issues at a
  time. Dragging and the Move dialog work between them.
- The board shows the name, goal and dates of the active sprint.
- The demo has no sprints, because its board and screenshots show the simpler case.

## Tests

- Privacy, permissions, bad input, paging and each change of state.
- Issues on the board before the first sprint and after the last is gone, a
  reopened issue, a category that changes, and a sprint completed twice at once
  or while issues move into it.
- The browser: create, plan, start, complete with both choices, edit, delete, by
  keyboard and by dragging, and the usual checks of width and accessibility.

## Left for later

- Sprint reports, estimates and changing the order of sprints.
- Showing closed sprints in the web app. The API and searches have them.
- Choosing the sprint on the issue page or when creating an issue.
- Hiding finished issues in the backlog of a team that starts using sprints. They
  can be moved to a sprint, which takes them along when it closes.
