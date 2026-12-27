# A17: Archive issues and projects

[Issue 225](https://github.com/occupysaas/gidora/issues/225) · [Plan](../superpowers/plans/2026-12-27-archive.md)

## Why

Old issues get in the way of searches and boards, but nobody wants to lose them. Until now the
only choice was to delete them.

**Done means:** whoever administers a project can put issues away, or the whole project. What is
archived disappears from searches, boards, reports about today and choices, and nobody can change it.
Its page, its key and links to it keep working for those who could see it, and say who archived it and
when. Bringing it back is as easy.

## Decision 1: who may

A project and its issues are archived and brought back by those who administer the project, which
includes server administrators. There is no new permission. Archiving takes issues away from
everyone's lists, as deleting does, so it isn't for everyone who can edit. A separate permission could
come later without changing anything else.

Nobody is notified. Webhooks get `jira:issue_updated` with the entry in the history, and for projects
the published `project_archived` and `project_restored_archived`.

## Decision 2: what is stored

`issues` and `projects` each get `archived_at` and `archived_by`. Archiving a project leaves its issues
as they are, so bringing it back also brings back exactly what was there, without the issues that had
been archived one by one.

The alternative was one mark on each issue, also for projects. Then archiving a project would write to
all of its issues, and bringing it back would need to know which were archived before.

- **Sub-tasks** go and come back with their parent. A sub-task with a parent can't be archived or
  brought back alone. Sub-tasks that the person can't see go along, as with moves, and the answer
  doesn't count them.
- **The children of an epic** stay where they are and keep the epic.
- **An issue in a sprint** leaves it, with an entry in its history. So the sprint's report shows it as
  removed. When it comes back, it is at the end of the backlog, or on the board if it isn't to do
  any more and the project has no sprints.
- **The trash wins.** A project keeps its archive mark in the trash. After restoring, it is still
  archived. A project whose import from Jira is running can't be archived.

## Decision 3: seeing and listing are two questions

`access.VisibleIssue` says who may see an issue. It stays as it is, and so do issue pages, keys,
links, histories, files and notifications that name an archived issue.

`access.Listed(issue)` is the new condition for lists that answer "which issues are there": the issue
isn't archived, and its project isn't either. `access.InProject(issue)` only asks about the issue. It
is for the pages of one project, which still show an archived project as it was.

| List | Condition |
|---|---|
| Searches, counts, dashboards, filters and their reports, scheduled rules | `Listed`, in one place: `search.compile` and `Filter` |
| Suggestions for JQL, labels | `Listed` |
| Boards, backlogs, sprints and their numbers, epics, components, versions | `InProject` |
| One issue by ID or key, links, parents, bulk results, history | none |
| Reports about the past of a project | none, but the issue doesn't exist from the moment it was archived |

The brief for this item asked to put the condition into `VisibleIssue` with an exception for a single
issue. The code speaks against that. About twenty of its uses are lists and about eighty aren't: they
lock, check, write, or say who hears about something. Those would all need the exception, and one that is
forgotten makes an archived issue's page lose its comments, or an administrator's change skip issues.
A forgotten `Listed` shows an issue too many to someone who may see it. A test reads the source and
fails if a new list in the packages for searches, boards and reports asks for neither.

## Decision 4: read-only in one place

Every change to an issue or a project goes through `access.RequireOnIssue` or `access.Require`. After
the check of the permission they refuse with 409 if the issue or its project is archived.
`access.RequireEvenArchived` doesn't. Only archiving, bringing back and deleting a project use it.

Some writes touch an issue without asking for a permission on that issue. They check for themselves:

| Write | Where it is refused |
|---|---|
| Edit, assign, move, estimate, delete an issue; bulk edits, moves and deletions; actions of rules | `RequireOnIssue` through `writable` |
| Comments, work, files, votes, watchers, web links | `RequireOnIssue` |
| Create an issue, also in bulk or by copying | `Require` for the project |
| A parent or an epic, on creation and later | `settleParent` for the parent, `RequireOnIssue` for the child |
| Links | `RequireOnIssue` for one end, `lockToLink` for the other |
| Rank, sprint, backlog, board | `Require` for the project, `Move` for each issue and the anchor |
| Sprints, boards, columns, estimates, components, versions, rules, members, name, key, lead, schemes | `Require` for the project |
| Another workflow for a project | `assign` in package workflows |
| Import from Jira | can't run into an archived project |

**The database is the second line.** Triggers on issues and on the tables with their content refuse a
change to an archived issue with an error of their own, which becomes the same 409. So a forgotten
check can't change anything.

**Upkeep** still reaches archived issues, because otherwise nobody could delete a status, a type or a
person's version again. These changes come from an administrator and concern many issues: replacing a status,
issue type, resolution, security level, component or version, and what restoring from the trash
repairs. They call `access.Upkeep`, which tells the triggers for this transaction, and write their usual
entry in the history. Order within a project isn't content: ranks may move.

**Members** of an archived project can't be changed either. Whoever wants to take someone's access away
brings it back first, or changes the group or the scheme.

Deleting an archived issue isn't possible: bring it back first. An archived project can be deleted
as usual.

## Decision 5: what permissions say

For an archived issue or project, `mypermissions` and `permissions/check` grant only
`BROWSE_PROJECTS`. So every button in the app that depends on a permission goes away, and programs that ask first
get the right answer. Without an issue or project in the question, archived projects don't count.

An archived issue answers with `archive`, which is Gidora's own: `by`, `at`, `project` if the whole
project is archived, and `canRestore`. A project has the published `archived`, `archivedBy` and
`archivedDate`, and `canRestore` in `properties`.

## Decision 6: operations

| Operation | Notes |
|---|---|
| `archiveIssues`, `unarchiveIssues` | Up to 1,000, in one transaction. Problems are grouped as published: not found, sub-task, archived project, no permission. An issue that is already as wanted isn't counted and is no problem. If nothing named could be used: 403 if permissions are the only reason, otherwise 400. |
| `archiveIssuesAsync` | Finds the issues when it is called, up to 10,000 instead of 100,000, and answers with the address of a task. It is a [bulk job](a14-bulk-changes.md), one at a time for each person. |
| `archiveProject`, `restore` | `restore` first looks for an archived project, which needs only the administration of the project, then in the trash. |
| `searchProjects` | `status=archived`. Without a status only live projects, as documented. |
| `GET /rest/gidora/1/project/{key}/archived-issues` | Own. A page of a project's archived issues, the last archived first, with a text to look for in the summary or a key. |
| `POST /rest/gidora/1/bulk/archive` | Own. The same as the other bulk changes, for up to 1,000 chosen search results. A list of 1,000 keys doesn't fit into JQL. |

Left out: `exportArchivedIssues` sends a link to a file by email, and Gidora has neither such files
nor a place for them. `deleteProjectAsynchronously` promises a task to follow, but deleting takes one
statement here, and tasks are lists of issues.

`includeArchivedProjects` in searches is refused if it is true, instead of being ignored.

**Locks:** projects in the order of their IDs, then schemes, groups and roles as before, then issues in the
order of their IDs, each followed by its sub-tasks. An issue of a project is only locked after its project.

## Decision 7: rules and schedules

Nothing changes in an archived project, so no events come up. Events and web requests that still wait when
it is archived are dropped, as with the trash. Schedules wait and go on after it is
brought back. Archiving an issue starts no rule: its actions couldn't do anything.

## Speed

`Listed` compares one column that is almost always empty and one short list of projects. No index has
the column: with 100,000 issues the existing ones still decide the plan. A partial index
serves only the page of archived issues.

The old and the new server answered the same requests in turns, each with its own copy of the database
from `scripts/large` with 100,000 issues. Median times in milliseconds of 24 answers, on a machine that
also did other work, so only the comparison counts:

| Request | Administrator, before | After | Member, before | After |
|---|---:|---:|---:|---:|
| Search: everything | 82 | 84 | 92 | 96 |
| Search: latest change first | 246 | 281 | 360 | 377 |
| Search: status and priority | 89 | 95 | 81 | 87 |
| Search: resolution | 296 | 320 | 245 | 263 |
| Search: a frequent word | 388 | 414 | 364 | 385 |
| Board: columns and counts | 280 | 231 | 293 | 329 |

Searches take about 2 to 8 % longer, and up to 14 % in one case. The board's numbers go both ways, so
that is noise, and its counts have the same plan as before. With every fifth issue archived, counts and
labels got faster than on the old server, and the other requests stayed close to it. A page of the 16,000
archived issues that a member could see there took about 35 ms, and with a text to look for about 55 ms.

## Tests

- Every write in the table above, on an archived issue and in an archived project: 409, and
  nothing changed. Then again directly in the database.
- The same upkeep in a project with an archived issue: it works, and the history says so.
- Searches, counts, suggestions, boards, epics, versions, reports: without the issue, and with it again.
- Both sides of each permission; hidden issues and projects are not found.
- Partial results, sub-tasks, sprints, the job by JQL, rules, webhooks, the trash.
- In the app: archive and bring back an issue and a project, the list, the filter, the bulk change,
  narrow, dark, German and Hebrew.

## Left for later

- Bringing many issues back at once in the app. The API can.
- Archiving old issues by a schedule: a rule can't archive.
- Searching across the archived issues of all projects.
