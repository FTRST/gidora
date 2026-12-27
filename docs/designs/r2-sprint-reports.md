# R2: Sprint reports

[Issue 198](https://github.com/occupysaas/gidora/issues/198) · [Plan](../superpowers/plans/2026-12-26-sprint-reports.md)

Follows [the history for reports](r1-report-history.md), [sprints](b4-sprints.md) and
[estimates](b7-estimates.md).

## Why

During a sprint a team wants to see whether it will finish in time. Afterwards it wants to
know what it finished, what it didn't, and what changed on the way.

**Done means:** the active sprint and each closed one have a page with a burndown. For a closed
sprint it also lists the issues that were finished, not finished, added and removed.

## Decisions

**One operation, `getSprintReport`**, for one sprint and a time zone. The published API has only
`getReportsForBoard`, whose answer is a list of objects without any described content. That can't carry a
report, so it is left out.

**All numbers come from `internal/reports`**, with the rights of today. The page always shows the
sentence from R1. Epics count like other issues, and sub-tasks don't count, as in all lists of sprints.
The query has the five seconds of R1, and so has the one that reads the names of the issues.

**The moment of starting is stored from now on**, in `sprints.started_at`. The start date alone isn't
good enough: people can change it, and it can lie in the future. Then "added after it began" would mean
something else after each edit. Sprints that were started before this version, or came with an
import, have no such moment, and the report uses their start date. The page says so then.
It also says when the sprint began if that was on another day than the start date beside it. In all
other cases it would only be noise.

**Days belong to the reader's time zone**, which the browser sends. The first point is the moment
when the sprint began, and the others are the ends of the days. The last one is now, or the moment of completion.
Every day counts. Leaving out weekends would need a calendar for each team, and people do finish
things on Saturdays.

**The guideline goes straight from the open work at the start to zero on the day of the planned end.** It
uses today's end date, and stays at zero if the sprint goes on. Work that is added later raises the
line of open work and not the guideline. A second line shows the finished work. So a day on which as much was added
as finished doesn't look like a day on which nothing happened. The other choice was a line for all work. It shows
the same, but green for what is done is a color that people know from the rest of the app.

**Estimates or numbers of issues.** With a field for estimates the page starts with their sum, and `?by=issues` in
the address chooses the other. Each sum says how many issues have no estimate. Sums are exact decimals.

**An issue is added** if it wasn't in the sprint when it began, and was at the end of a later day or
when the sprint ended. **It is removed** if it was in the sprint at one of these moments and not at the end. An issue can be
both. One that came and went within a day is left out: that is usually a slip, and the
burndown doesn't show it either. An issue has the estimate that it had when it was last seen in the sprint.

**A status without a known category counts as open.** That happens for statuses that were deleted before R1, and
for names that an import didn't find.

**Imports.** An issue counts even if its past is a guess, and one sentence says that some are. It only
appears for issues that the reader sees, so it tells nothing about hidden ones. The closed sprints page counts
what the import recorded, which uses today's status. The two can differ if the history of the issue
says something else.

**No burndown** when the sprint hasn't started, when its start or end isn't known, or when it has more than 400
days up to its planned end. The page says which. The lists of a closed sprint are shown as far as they are
known.

**No chart library.** `SeriesChart` draws lines or bars, and R3 can use it for velocity and progress over time.

- It is as wide as its place, so its text keeps its size on a phone. Labels that don't fit are left out.
- Lines differ in their style and their markers, and bars in being filled or outlined. The colors are black or white for
  open work, green for finished work and gray for the guideline. Red stays for actions and errors.
- Pointing at a day shows its numbers.
- A button shows the same data as a table, for everyone. A table that only screen readers find would be no
  help to people who use a keyboard or enlarge the page. For a screen reader the drawing is one picture with a name.

**Time runs from left to right in Hebrew too.** Graphs in Hebrew schoolbooks and newspapers have their axes this
way, like numbers. The legend, the table and all text around it run from right to left. A
native reader should confirm this.

**The report is about the whole sprint**, whichever board someone comes from. A board's filter
would give one sprint several burndowns, and filters see only what issues are like today.

**The page is `/projects/KEY/sprints/ID`.** The board, the backlog and the closed sprints link to it, and so
does the message after completing a sprint. Opening it by itself would take people away from the board.

## What changes

- A migration with `sprints.started_at`, set by the operations that start a sprint. No lock is new: starting has locked the
  project and the sprint already, and the report takes none.
- `internal/boards/report.go`, and `InTime` and `MaxDays` in `internal/reports`.
- `SprintReportPage.vue`, `ReportIssues.vue`, `burndown.ts`, `ui/SeriesChart.vue` and `ui/scale.ts`.

## Tests

- Someone who isn't a member, a hidden issue, a sprint that is missing or deleted, a bad time zone.
- A sprint with issues that are finished, not finished, added, removed, and both.
- Estimates that change, are missing, or are off. Exact sums.
- A start date that is edited, an older sprint, one without dates, one that is too long.
- An imported issue. A status without a category.
- The scale of the axis, the guideline, and the page: the choice, the table by keyboard, each way
  to reach it, failures, and the usual checks of width and accessibility.

## Left for later

- Velocity and progress over time (R3), and the report on a dashboard (R6).
- The lists for an active sprint. The board shows its issues.
- Days off.
