# B5 Manage sprints in the web app

[Issue 161](https://github.com/occupysaas/gidora/issues/161) · [Plan](../superpowers/plans/2026-12-26-manage-sprints.md)

## Why

[B4](b4-sprints.md) lets teams plan, start and complete sprints. After that a sprint
is hard to find again, planned sprints stay in the order in which they were created,
and a team that starts with sprints late has all its old finished work in the backlog.

## What exists already

The backlog page can rename, edit and delete the active and future sprints. That
stays as it is. The API can also rename and delete closed ones.

## Decisions

**Closed sprints have a page of their own**, `/projects/KEY/sprints`, linked from the
backlog page. On the backlog page they would push the work to plan further down with
every sprint. The newest is first, 20 at a time. Each shows its name, goal, dates and
how many of its issues were finished, and loads the issues when someone asks.

**The numbers say what was true when the sprint closed.** The issues below them show
the status that they have now, so the two can differ. The page says so. Issues that
were deleted since are in neither.

**Hidden issues aren't counted.** `getSprintCounts` counts only the issues that the
viewer may see, and the closed sprints follow it. So two people can see different
numbers for one sprint. It also answered 0 and 0 for every closed sprint, because it
only looked at the issues that are in a sprint now. It reads the record now.

**One operation of our own**, `getClosedSprints`, returns a page of sprints with their
numbers. The documented list has no numbers and starts with the oldest, so the page
would need a request for each sprint and would have to count from the end.

**Editing a closed sprint** changes its name and goal, as the API allows, with the
permission to manage sprints. The dialog leaves out the dates.

**Deleting a closed sprint** also needs the permission to administer the project, in
the API as well as on the page. It removes what the team achieved, and the issues
that it finished can be in the backlog again. The other choice was to keep it with
everyone who manages sprints, which is every member at first. The server checks this
after it has locked the sprint, so closing it at the same moment can't get around it.

**Order.** `swapSprint`, the documented operation, exchanges two future sprints of one
board. Anything else gives 400. A sprint has a position, which is empty at first, and
sprints sort by that or else their ID. A swap exchanges these numbers. New sprints
come last without knowing about positions, and no two sprints can have the same one.
A list of positions that is written again on each change would need every place that
creates a sprint to take part.

Buttons move a future sprint up or down. They work with a keyboard and by touch.
Dragging a whole section would be hard to use on a long page.

The same order applies to the documented list, the backlog page, the choice of the next
sprint when one is completed, and `ORDER BY sprint` in searches. The state still
comes first in the list: closed, active, future.

**Leaving out finished issues** is a switch for the project, off by default. When it's
on, every issue in the Done category that is in no active or future sprint is left
out of the backlog. B4 already leaves out those that a closed sprint finished, and
this extends the same condition, so the backlog, `properties.inBacklog` and the
history's location can't disagree. It's worked out when reading: it moves nothing,
writes no history and can be switched back. Archiving the issues instead would
change all of them.

The switch needs the permission to manage sprints. Others see a note while it's on.
It has no effect on a board without sprints, and appears only with them. The dialog
for the first sprint offers it too. That saves the switch before it creates the
sprint, so if either fails nothing visible has changed.

**An issue can now be on neither page** without a closed sprint. The issue page used to
guess from the closed sprints whether to link to the board. `properties.listed` tells
it instead.

## What changes

- A migration with `sprints.position` and `projects.backlog_without_finished`.
- `swapSprint` from the public description, and `getClosedSprints`,
  `getBacklogSettings` and `setBacklogSettings` of our own.
- `ClosedSprintsPage.vue`, and the switch and the buttons on the backlog page.

## Tests

- Privacy, permissions and bad input for each operation.
- Swapping, then creating, starting and searching. Swaps at the same time.
- Closed sprints: order, pages, numbers with a hidden issue, who can delete.
- The switch: on and off, reopened issues, a board without sprints, no history.
- The browser: each of these by keyboard, and the usual checks of width and
  accessibility.

## Left for later

- Sprint reports (#37).
- A finished issue that someone moves from a sprint to a backlog without finished
  issues stays in view until the page loads again.
- If two people reorder at once, a move exchanges the two sprints that the person
  saw next to each other, even if others are between them by then.
