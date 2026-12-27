# Jira import

[Issue 39](https://github.com/occupysaas/gidora/issues/39) · The design for the whole area. Each item adds its own.

## Why

People can only judge Gidora with their own projects in it. An import has to be
safe to try, and honest about what it leaves behind.

## How it works

Someone who runs a Gidora server starts the import there, with the address of a
Jira Cloud site, an email address and an API token of that site. Gidora reads
the chosen projects through Jira's documented REST API and never changes
anything in Jira.

1. **Check.** Reads everything except files, writes nothing, and lists what will come over,
   what will change and what won't come over, with counts and example keys.
2. **Import.** Writes the projects. It can be stopped and started again.

## Decisions

**Read the REST API, not an export file.** The API is documented and is a permitted
source. The format of Jira's backups isn't documented. A CSV file has no reliable
history, comments or people. The cost is speed: a large site takes hours.

**Write to the database directly.** Gidora's own API can't keep issue numbers,
authors and dates, for good reasons. The importer applies the same checks to
text, links and values as the API does, because the content comes from
elsewhere.

**A command first, a page later.** `gidora import-jira` needs no new
permissions, and the server doesn't have to store a token. The token is read
from the terminal or standard input, never from an argument, and never logged.

**Keys stay.** `SHOP-12` is still `SHOP-12`, so links in texts and commits keep
their meaning. If Gidora already has a project with that key, the import
refuses it. Numbers that are missing in Jira stay unused.

**People are matched by email address.** Jira hides many addresses. The check
writes a file with everyone it found, where the administrator can fill in the
rest. Anyone without an account gets a new one that is inactive and has no password.
So the import gives nobody access who didn't have it. Unknown addresses become
`<account ID>@jira.invalid`, a domain that can never receive email.

**Nobody gets in before the end.** Until a project is complete, only server
administrators can see it. Then the active people who are matched and are members
of the project in Jira become members with the default role, and the lead
administers it. The import sends no notifications and no email.

**Restricted stays restricted.** A comment that is restricted in Jira comes over
only if Gidora has a [role or group with the same name](p11-private-comments.md).
The import leaves out the others, and counts them.
Issues with a security level get a level that only the project's administrators
see. Being wrong in the other direction would show secrets.

**Nothing is lost silently.** What has no place in Gidora is in the report. The original
of each issue is kept in the database, unseen by the API, so that later
versions can use it, for example for links between issues.

| In Jira | In Gidora |
| --- | --- |
| Issue types | The same name, or else Task with a label such as `jira-type-sub-task` |
| Statuses and workflow | Statuses by name and category, and one workflow for each project where every move is allowed. Rules don't come over |
| Priorities | The same name, or else Medium |
| Resolution | Finished issues keep theirs by name, or get the default. Missing names are added |
| Description, comments | As they are. Unsafe links are removed |
| History | With its authors and dates, for fields that Gidora has |
| Custom fields | The kinds that Gidora has (J3) |
| Sprints | Those on the project's Scrum boards used by imported issues (J3) |
| Files, watchers | J4 |
| Components | By name, with the description (A7). Leads, and components without issues, stay behind |
| Versions | By name, with description, release date and marks, ordered by release date (A8). Start dates, and versions without issues, stay behind |
| Sub-tasks, links, work logs, votes | Only in the original |
| Schemes, permissions, filters, dashboards, automation | Not at all |

**Stopping is safe.** A table maps each Jira ID to its row in Gidora. Issues are written
in pages, each with its mappings in one transaction. A second run continues after
the last page. A finished project isn't updated again: delete it and import it anew.

**Jira's limits.** One request at a time. On status 429, wait as long as
`Retry-After` says. Retry other failures a few times, then stop with a message that
says how to go on.

**Only that site.** The address must be `https`. The token goes to that host
only, also when an answer redirects to another one, as it does for files.

## Tests

A made-up Jira in Go answers with shapes from the public API description, with
several pages, status 429, dropped connections, hidden addresses, restricted
comments and unknown types. Nobody else's site is ever used. J6 tries the import
with the maintainer's own free account and made-up data.

## Left for later

Jira Data Center, updating a project that was imported before, and importing
into an existing project.
