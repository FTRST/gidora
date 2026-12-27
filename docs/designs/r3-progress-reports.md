# R3: Velocity and progress over time

[Issue 199](https://github.com/occupysaas/gidora/issues/199) · [Plan](../superpowers/plans/2026-12-27-progress-reports.md)

Follows [the history for reports](r1-report-history.md), [sprint reports](r2-sprint-reports.md) and
[shared filters](a13-shared-filters.md).

## Why

One sprint says little. A team wants to see how much it usually finishes, whether work piles up
before a status such as "Review", and whether more issues arrive than it finishes.

**Done means:** each project has a page with its velocity and its issues by status over time, and each
filter that someone can use has a page with the issues created and finished.

## Decisions

**Three operations of our own:** `getVelocity` and `getStatusHistory` for a project, `getFilterProgress` for a
saved filter. The published API has no content for reports (see R2).

**What a person sees follows R1 and R2.** The issues that they can see today, in the past too, with the same
sentence on each page. Days are those of the browser's time zone. A status has the category of that
day. All states of a report come from one snapshot, and it takes no locks.

### Velocity

**It belongs to the project, not to a board**, unlike in the brief for this item. All boards of a project share its sprints, and the report of a sprint
ignores the filter of a board. With the filter, a sprint would have other numbers here than in its
own report. The boards link to the page.

**The last ten closed sprints**, the oldest first. A choice of more would mostly show a team that
has changed since. All are read in one pass over the history.

**Planned is everything in the sprint when it began, finished or not. Finished is what was in it and finished when it
was completed.** Both are the numbers from the report of the sprint, and use the same code for its start. So an
issue that was finished before the start counts in both. If the start isn't known there is no number for planned, and
without the moment of completion there is none at all. Zero would be wrong.

**Estimates or numbers of issues**, chosen as in R2. Work without an estimate is named next to each sum.
Below the chart, a list has each sprint with a link to its report. There is no average: it
invites forecasts, which are out of scope.

### Issues by status

**All issues of the project count**, also epics and sub-tasks, because each has a status of its own. In
velocity sub-tasks don't count, because people plan with the parent. The page says so.

**The chart shows the categories, or one status.** A workflow can have thirty statuses, and nobody can tell thirty lines
apart, least of all without colors or on a phone. A list below the chart has every status with its number on the
first and the last day, which shows at once where work piles up.

**What happened to the statuses:**

| What | Now |
|---|---|
| Renamed | It has today's name on all days. |
| Changed its category | Its issues move from one line of the categories to the other on that day. Its own line doesn't change. |
| Deleted | It stays in the list with its last known name while a day has issues in it. |
| Category not known | A line of its own, "Unknown category", which only appears if it is needed. R2 counts such issues as open, but this chart is about the categories themselves. |
| An issue in another project | Gidora can't move issues between projects. If it could one day, an issue would count where it is now, on all days. |
| A project in the trash | It has no reports, and its issues are in no filter. After restoring it, everything is as before. |

### Created and finished

**The filter runs as the person who looks**, as it is saved now, and finds what fits today. "Issues that fitted the filter on that day"
would need the history of every field. If the query names something that this person can't see, or
that is gone, the answer is one message that doesn't say what, as for boards. That goes for the owner too.
A filter that they can't see doesn't exist.

**An issue is finished on a day if its status was in a finished category at the end of that day, and not at the end of
the day before.** So the numbers agree with those by status. An issue that is reopened and
finished again counts each time, and one that was finished only for an hour doesn't count. The other choice, only the
last time, would change the numbers of last month whenever someone reopens an issue. If an administrator makes "Review" a finished
category, all its issues count as finished on that day, as they do in the other reports.

**The server answers by day, and the page adds up weeks.** So the days of a week always
add up to it. Weeks begin on Monday everywhere, as in the settings for emails. For weeks the period begins with a
Monday, so that the first one is whole. The present one isn't over yet.

### How far back

**At most 400 days**, the limit of R1, for reports with days. The page offers 30, 90 and 365 days. More gives 400
with an error for `to`. A query that takes over five seconds gives 503, and the page says that a shorter
period or a narrower filter can help. A report never leaves days or issues out silently.

### The page

**`/projects/KEY/reports`** has velocity and statuses. Each loads by itself, so that one that fails doesn't hide the other.
**`/filters/ID/report`** has the third. All choices are in the address. The board, the backlog, the closed sprints and the
search link to them.

**Each report is a component that needs only an ID, a period and what to count.** It reads its own data and
knows nothing of the address, so that dashboards (R4 to R6) can show it.

**`SeriesChart` gets one more kind of line**, dotted with diamonds, for work in progress. The categories are then told
apart by the stroke and the marker, not only by color. A long chart on a phone had no markers at all. Now some points
keep theirs. The table is the same as before.

## Numbers

Milliseconds, median and slowest of seven, measured as in R1: `go run ./scripts/large reports`, by hand, for the
administrator · the usual member · the person who sees one issue in twenty. PostgreSQL had two processors and 1 GB.

| What | Days | Time |
|---|---|---|
| All 100,000 issues of a project | 90 | 652 / 730 · 549 / 553 · 119 / 127 |
| The same | 400 | 1062 / 1099 · 907 / 1373 · 159 / 242 |
| The last ten sprints, 1,645 issues | – | 89 / 91 · 88 / 92 · 85 / 99 |
| A filter that finds 100,000 issues | 90 | 607 / 648 · 510 / 519 · 87 / 97 |
| The same | 400 | 925 / 937 · 774 / 788 · 107 / 115 |
| A filter that finds 10,400 issues | 90 | 195 / 374 · 131 / 165 · 42 / 49 |

Through the API, on a busy computer, the statuses of 100,000 issues over 365 days took 1.5 to 1.6 seconds and 4.7 at most.
That is close to the limit of five seconds, so a much larger project can get the message about a shorter period.

## What changes

- `internal/reports`: `Read` takes several sprints, `ReadFilter` a query, and `Period` the start of a period too.
  When an import ended now belongs to each issue, since a filter finds issues of many projects.
- `internal/search/filter.go`: `FilteredAs`, which also lets server administrators use `membersOf()`.
- `internal/boards/progress.go` and `internal/filters/progress.go`. No migration.
- `SeriesChart.vue`: the new line and the markers.
- `VelocityReport.vue`, `StatusReport.vue`, `FilterReport.vue`, two pages, and `progress.ts`.

## Tests

- Someone who isn't a member, a hidden issue and a filter that isn't shared.
- Velocity equals the report of each sprint: added, removed, estimates that change, older sprints without a moment of starting, and without any dates.
- Statuses that are renamed, deleted, or change their category. A project in the trash.
- An issue that is reopened, finished twice, created and finished on one day, and finished for an hour.
- A shared filter for two people, one that names something hidden, and a broken one of one's own.
- 400 and 401 days, wrong days and time zones, and a period in the future.
- The pages: choices, tables, failures, and the usual checks of width and accessibility.

## Left for later

- Reports on a dashboard (R4 to R6), and forecasts.
- Lists of the issues behind a number.
