# R1: What issues were like on a day

[Issue 197](https://github.com/occupysaas/gidora/issues/197) · [Plan](../superpowers/plans/2026-12-26-report-history.md)

Follows [history](w3-comments-activity.md), [sprints](b4-sprints.md), [estimates](b7-estimates.md)
and [security levels](p7-issue-security.md).

## Why

A burndown needs to know what each issue was like on each day: its status, its sprint and its
estimate. If every report worked this out by itself, two of them would soon disagree, and one of
them would forget who may see what.

**Done means:** one place in the code answers this for a project or a sprint and many moments
at once, fast enough for 100,000 issues. Nothing in the app shows it yet. R2 and R3 do.

## Decisions

**Work it out from the history each time.** The code starts with the issue as it is now and undoes
its changes, the newest first. The other choice was to save a state each day. That is a second
truth, which has to be repaired when a job didn't run, has one time zone, and would keep data
about deleted issues. See the numbers below: the history is fast enough.

**One package, `internal/reports`, with two functions.** `Read` calls a function for each issue with
its states at all the moments, after one pass over the history. It keeps only one issue in memory.
`Days` turns two dates and a time zone into moments. There is no operation in the API,
because R2 and R3 need different ones.

**A state is what was true just before the moment.** At the moment when a sprint was completed
it still has all its issues, finished or not.

**Rights of today.** Reports use `VisibleIssue`, as every list does. So two people can get different
numbers, and someone who loses access to an issue no longer finds it in last month's report either. The
rights of that time would show issues that are hidden now.

**Every report says so, always, with the same words**, whether or not something is missing. A note that
only appears when something is hidden would reveal it. R2 and R3 add this sentence in all
languages:

> This report counts the issues that you can see today. Deleted issues are missing. Other people may
> see other numbers.

**A day belongs to the time zone of the reader**, as the browser tells it, in a parameter
`timeZone`. The app shows every other time like that. The zone in the settings of a person is only for
emails, and a project has none. A day ends when the next one starts, so days on which clocks change
are shorter or longer. Today ends now. A report has at most 400 days.

**The estimate is that of today's field**, for all days. Adding hours of last month to points of this
month would make no sense. As in the sums on the board, there is no estimate while the field
is in the trash, or for an issue whose type no longer has the field.

**The category of a status is that of the time.** An administrator can make "Review" a finished status.
That must not change the report of a sprint that ended before.

**Limits.** Read-only, one snapshot, and an error after five seconds for each query, as for searches. It takes no locks.

## What the history doesn't say

| What | Now |
|---|---|
| A new issue | No entry, and none needed: the oldest change says what was before it. |
| A finished issue when its sprint is completed | It leaves the sprint without an entry. `sprint_issues` says who was in it and `completed_at` when it ended. An entry would be a change on the page that nobody made. |
| Other issues of a completed or deleted sprint | Had entries with IDs already, hidden issues too. |
| A deleted sprint | Counts as no sprint, on every day. For its unfinished issues the history has its ID, for its finished ones nothing is left, and a report must not know half of them. |
| A sub-task moves with its parent ([A6](a6-epics-subtasks.md)) | No entry. Lists and sums of sprints leave sub-tasks out, because people plan with the parent. So a report on a sprint leaves them out too, and their state never has a sprint. |
| The category of a status changes | **Nothing recorded this. Now the table `status_categories` does.** |
| A deleted status | The history has its ID and name. **Its category was lost. Now it stays in the same table.** |
| Statuses replaced by an edited workflow or on restoring a project | Had entries with IDs already. |
| Issue types replaced, fields limited to types or in the trash | They only decide whether an estimate shows, by the rule above. The history stays, so it comes back. |
| Another field for estimates | Needs no entry, by the rule above. |
| Moves to and from the backlog without sprints, and ranks | Not part of a state. |
| Custom fields called "status" or "sprint" | Told apart by their `fieldId`. |

A trigger fills `status_categories`, because the workflow editor, the import and the demo all write
statuses. It keeps no names or issues.

**What a report can't know:**

- **Deleted issues** are gone from every day, because nothing about them may remain. Projects in the trash
  have no reports, and come back as they were.
- **Categories before this version.** Statuses count with the category that they had at the upgrade. Those that
  were deleted earlier have none.
- **Imported issues.** They exist from the date on which they were created in Jira. The import
  brings the history of statuses and estimates, if there was one, but not of sprints. Values without a history are
  today's, marked as unsure for the time before the import ended. The closed sprints of an issue are known, and it
  counts as in each until that was completed. A status that its project no longer had in Jira has a name
  and neither ID nor category.
- If an imported project was in the trash, Gidora only knows when its import began, and uses that.

## Numbers

`scripts/large fill` now also writes changes of statuses, estimates and sprints: 743,000 entries,
of which 302,000 count for reports. PostgreSQL had two processors and 1 GB. Milliseconds,
median and slowest of seven, through `Read`, for the administrator · the usual member · the person who
sees one issue in twenty. `go run ./scripts/large reports` measures them again. It is started by
hand and only reports, since no test may depend on how fast a computer is:

| What | Days | Time |
|---|---|---|
| 100,000 issues | 90 | 792 / 1035 · 537 / 590 · 114 / 122 |
| 100,000 issues | 400 | 966 / 994 · 832 / 1174 · 142 / 145 |
| 20,000 issues with sprints | 90 | 199 / 220 · 178 / 184 · 80 / 85 |
| The active sprint, 1,600 issues | 14 | 77 / 102 · 73 / 81 · 73 / 83 |
| A closed sprint, 172 issues | 14 | 75 / 97 · 72 / 85 · 76 / 81 |
| 200 issues | 90 | 3 / 23 · 3 / 4 · 3 / 4 |

These entries are much alike, and PostgreSQL remembers what it found in equal ones. Without
that, the query for 100,000 issues took 1.2 seconds.

Three things made the difference:

- **No prepared statement.** From the sixth report on, PostgreSQL used one plan for all projects, and even
  a single sprint took over five seconds. Searches had the same problem ([P13](p13-large-projects.md)).
- **Issues first, then their history.** In the other order a project with 200 issues took over a second.
- **A small index of the entries about sprints**, 64 kB here. Without it, a sprint took 0.6 to 1.1 seconds.

## What changes

- A migration with `status_categories`, its triggers and the index.
- `internal/reports`, and `Zone` in `internal/notifications`.
- `scripts/large`: more history in `seed.sql`, and the command `reports`.

## Tests

- One issue through all kinds of changes, asked for all moments at once and for each alone.
- Someone who isn't a member, a security level, a deleted issue and a project in the trash.
- A sprint completed, at that very moment and after, moved issues, a second and a deleted sprint.
- A category that changes, a status that is replaced and deleted.
- The field for estimates changed, in the trash, limited to a type, and called "status".
- An imported issue with and without a history.
- Days when clocks change, also at midnight, today, the future, and bad input.
- The upgrade.

## Left for later

- The history of sprints from Jira.
- **When a sprint really began isn't stored**, only its start date, which people can change. R2 has to
  decide whether that is good enough for "added after it began".
- The operations and pages (R2, R3), and issues of a saved filter (R3).
