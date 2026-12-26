# B7 Estimates

[Issue 163](https://github.com/occupysaas/gidora/issues/163) · [Plan](../superpowers/plans/2026-12-26-estimates.md)

## Why

A team that plans a sprint wants to know how much work is in it, not only how many
issues. Number fields can hold an estimate already, but nothing adds them up.

## Decisions

**The estimate is a custom number field.** The published board operations name a field by
its ID, and an imported project already has its estimates in one. History, search,
screens and permissions work without anything new. A column of its own on the issue would
need all of that again.

**Each project chooses its field**, or none, which is the start for every board. Its
administrators do that on a page of their own, linked from the board and the backlog.
The setting belongs to the project, because each has one board. If no number field exists,
a server administrator can create one there with one button. That only creates it: fields
are shared by all projects, so nothing uses it until someone saves.

**A field in the trash turns estimates off** wherever it was chosen. The choice stays, so
restoring the field brings them back. A deleted field leaves an ID that finds nothing.
A foreign key would clear it, but deleting a field would then lock projects after the
screen revision, the opposite order to every save of an issue.

**The published operations.** The configuration of a board names the field, also for a
board without sprints, although the description has it for Scrum only. A Kanban board without
estimates has no `estimation`, as before. Reading and setting the estimate of an issue
takes a board, and the issue must be in its project. An issue without an estimate has
the value `null`, and an empty text clears it.

**Setting it is an edit like any other**: the permission to edit the issue, issue
security, the edit form with its required fields, the history and the notifications.
The published description ignores the form. Here a field that an
administrator took off the form would then have a way around it.

**The server adds up.** PostgreSQL adds the exact decimals, over every issue of a list and
not only the loaded ones. The browser would add rounded numbers. The sums of the columns come
with the columns, so that they can't belong to other ones. The sums of the backlog and its
sprints have an operation of their own.

**Hidden issues aren't in a sum**, exactly as in the count beside it. So two people can
see different sums. Telling them that something is missing would reveal that hidden
issues exist.

**Issues without an estimate are counted beside the sum**, because a small sum can mean little work
or little planning. Zero is an estimate.

**After a move the page asks for the sums again.** If that fails they disappear, because old ones
would be wrong. The other choice was to add in the browser.

**A button on each row of the backlog** opens a dialog with one field, since estimating many
issues in a meeting is what the backlog is for. It shows for people who can edit all
issues of the project. Others can use the issue page. The board has no such button.

## What changes

- A migration with `projects.estimate_field_id`. It changes nothing for existing boards.
- `getIssueEstimationForBoard` and `estimateIssueForBoard` from the public description.
  `getEstimation`, `setEstimation` and `getBacklogEstimates` of our own, and
  `estimates` in `getBoardColumns`.
- `internal/boards/estimates.go` and `internal/issues/estimates.go`.
- `EstimatesPage.vue`, `EstimateDialog.vue`, and the sums on the board and the backlog.

## Tests

- Privacy, permissions and bad input of each operation, and the published shapes.
- Sums with hidden issues, decimals, negative and missing values, several statuses in one
  column, sprints, and finished issues that the backlog leaves out.
- A field in the trash, restored and deleted. A field that isn't on the form.
- The browser: the setting, the sums after a change and after a move, by keyboard, and the
  usual checks of width and accessibility.

## Left for later

- Reports (#37), and sums for closed sprints.
- An import doesn't choose the field. It brings the values if Jira kept them in a
  number field, and an administrator chooses it afterwards.
- The page about fields doesn't say which projects use one for estimates.
