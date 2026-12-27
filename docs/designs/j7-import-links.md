# J7 Parents, links, work logs and votes

[Issue 289](https://github.com/occupysaas/gidora/issues/289) · [Design of the import](jira-import.md)

## Why

The import was written before Gidora had epics, sub-tasks, links, work logs and votes. It
left them in the original data. A team that moves loses the structure of its work, and the
time that people logged.

**Not here:** history entries about them, bringing them into projects that were imported
before, ranks, and parents in another project.

## Decisions

**Types and parents.** A type keeps its name if Gidora has it at a level that fits. A
sub-task under another name, such as "Subtask", gets the first type for sub-tasks, and an
epic under another name the first type for epics, with a label unless only spaces, hyphens
or capitals differ. A sub-task needs a parent here, so one whose parent doesn't come over
becomes Task with a label, as before.

Parents are set in the last step, because a parent can have a higher number than its child.
Until then nobody but server administrators sees the project. Sprints come after the
parents, so the rule that a sub-task is where its parent is holds.

**Links between issues** are also made in the last step, from the original data of the
issues of this project. Jira lists a link on both issues. So a link to a project that is
imported later is made then, when the second end arrives. This needs no list of waiting
links. The report counts links whose other end isn't here. A link to an archived issue
stays behind, because archived issues don't change.

**Kinds of links** match by name, ignoring case. Others are added with Jira's
descriptions. An import never changes the descriptions of a kind that exists.

**Work logs** are read and saved with the page of issues, like comments. Jira sends the
first 20 with the issue. Only issues with more need further requests. A limit for a role or
group follows the rule for comments: kept if Gidora has one of the same name, otherwise the
work log stays in Jira. Estimates come with the issue.

**Votes** follow the rule for watchers: one request for each issue that has any, matched
people only, and the state is saved so that nothing is asked twice.

**Web links** need one request for each issue, because an issue doesn't tell whether it has
any. The alternative was to leave them out, which nobody would notice until a link is
missed. The check doesn't ask, so its report says nothing about them. Addresses follow the
rules of Gidora's own operation: a link with a refused address stays behind, a refused
icon is dropped.

**No history.** Jira's entries name its own IDs and give the texts of issues that a reader
may not see. They stay counted as unsupported.

**No side effects.** As before: no notifications, webhooks or automatic watches.

## What changes

- `internal/jira`: `relations.go` for the last step, `weblinks.go`, `worklogs.go`, and
  `watchers.go` for votes too.
- `internal/issues/web_links.go` gives its check to the import.
- The report, its texts in five languages, the guide and the known gaps.
- No migration. An import that stopped before this version continues, but its pages that were
  saved already get no work logs or estimates, and their sub-tasks stay tasks.

## Tests

- Parents above and below their child in number, of another project, at a level that
  doesn't fit, and a sub-task whose parent isn't there.
- Links inside a project once, between two projects in either order, to a project that
  isn't imported, to an archived issue, and a new kind.
- More work logs than fit one page, limited ones, votes, refused lists, web links.
- Stopping after every request and continuing gives the same data.
