# J6 Try the import with a real Jira, and a guide

[Issue 131](https://github.com/occupysaas/gidora/issues/131) · [Import design](jira-import.md)

## Why

Until now the import had only met a made-up Jira, built from the public description.

## Decisions

**Two projects cover enough.** A company-managed Scrum project and a team-managed Kanban project,
because roles, types and boards differ between them. More issues than one page, more comments than one page, every
kind of custom field that Gidora has and three that it lacks, sprints in each state, files with
unusual names, a restricted comment and a deleted issue. [What was observed](../compat/observations/2026-12-27-import.md).

**Compare every field, not samples.** All 66 issues were read from both sides through the public
API. They agreed in everything that Gidora can hold.

**Leave apps out of the members.** Jira gives its own apps a role in each project. They became inactive accounts
and members. Ask `user/bulk` for the type of each member's account. If Jira refuses, keep them
as before. An app that wrote a comment still gets an account, so that the comment has an author.

**Count only what a person entered.** The report called Jira's internal order of issues and a chart value
unsupported, on every issue. That hid the values that really stay behind.

**Say that epics lose their issues.** The report only counted sub-tasks. Count every parent.

## Left for later

Bring over parents, links, work logs and votes, which Gidora has had since the import was built.
