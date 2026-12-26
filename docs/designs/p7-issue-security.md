# P7 Security levels for issues

[Issue 77](https://github.com/occupysaas/gidora/issues/77) · [Plan](../superpowers/plans/2026-12-26-issue-security.md)

## Why

Some work is private even inside a project. The same rule must cover a
download, a count and an email as covers opening an issue.

## Decisions

A project can share a named scheme or have none. A scheme has a description
and named levels with descriptions. A level adds together people, groups,
project roles, the lead, reporter and assignee, as in P6. It grants no project
access. Without a level everyone who can browse sees the issue. With one,
only members who can browse and server administrators see it. Giving project
administrators an exception would make private work visible to every lead.

Use access.VisibleIssue(alias, viewer) in SQL before counting or paging.
A null level needs no membership lookup. For a fixed viewer PostgreSQL can
hash pairs of project and level once, plus the level IDs for reporter and
assignee. Compare those accounts on the issue itself. A viewer column lets
each recipient be checked separately. This avoids expanding every issue
into a list of readers. This is the expected plan, without a benchmark.

SET_ISSUE_SECURITY starts with the Administrator role in each permission
scheme. Explicit changes including clearing need it. An omitted level on
creation takes the default. Refuse a level that locks out the creator or
setter, even a default. Check a new assignee against the final row. Giving
away an issue may end access. Save custom values before that happens and
finish history and delivery under the same locks. Return 204 on lost access.

Only server administrators make changes to schemes. Project administrators
can read theirs. Other readers can discover levels through project membership
or an issue they can see. Create metadata assumes the caller reports the
issue. Leave out the name of a default they cannot see. Assignable people
include those who would gain access as assignee. Mentions need access now.
The security field stays independent of screens. JQL resolves visible IDs
before matching visible names across schemes. A reporter or assignee learns
a level through a visible issue in that project.

Use the documented reads, creation and deletion. One versioned PUT saves
a scheme with levels and members or switches a project. Separate calls could
leave issues exposed after a failed save. The contract overlay adds the
scheme version and its members to the closed response schema. Names are
unique ignoring case and limited to 80 characters, like permission schemes.
A switch sends the previous ID and version, zero for no scheme. The editor
also sends the destination version. Omitted lists stay unchanged. For each
removed level still in use, choose a retained level or the explicit value
`none`. Protect the default until changed and
refuse deletion of an assigned scheme. Deleting a group or role drops its
memberships because copying them could give others access.

### Locks

Lock project, permission scheme, security scheme, groups and roles by ID,
then workflow and issue. Read access again after waiting. Editing a scheme
takes it exclusively before resolving holders. A project switch locks the
project and shares both schemes by ID. It needs no group or role locks
because the administrator account is locked. The SQL watcher function
uses the same condition as Go, checked by a source test. Whole-project work keeps hidden rows in
rank spacing, sprint moves and history. Only visible rows count toward
the sprint confirmation. Workflow edits already require server administration.

## What changes

A migration adds optional references, levels, memberships and grants.
Issue reads, people, JQL, notifications and permissions share the check.
People gains an editor. Project settings map levels. Issue forms, lists
and cards show security.

## Tests

Compare a hidden issue with a missing one across endpoints, then grant
access. Exercise member kinds, stale saves, defaults, assignment, ranking,
sprints, deletion, upgrades and the browser. Check SQL sources for omissions.

## Left for later

Private comments and fields, and hiding gaps in issue numbers.
