# J2: Import projects and issues

[Issue 127](https://github.com/occupysaas/gidora/issues/127) · [Import design](jira-import.md)

## Why

A trial needs the real keys, dates and authors. Ordinary issue creation assigns
new numbers, starts watches and sends notifications.

## Usage

Run the matching server once to bring the schema up to date. Set
`GIDORA_DATABASE_URL`, [check the projects](j1-jira-check.md), fill in hidden
addresses in the private CSV and review who can browse under Default.

```sh
gidora import-jira -site "$SITE" -email "$EMAIL" -project SHOP -people people.csv -admin "$ADMIN"
```

Repeat `-project` for more keys. Omit `-people` to use Jira alone. Omit
`-admin` only with one active server administrator. Enter the token as for
the check. Leave projects alone until finished. Repeat after interruption.
Protect database copies. They contain original issue data, including text
and personal information that the API never returns as original JSON.

## Decisions

**Start together, finish separately.** Reserve all keys under the project key
lock so a conflict, even a former key, rolls back the whole start. Both modes
require 2 to 10 capital letters or digits starting with a letter. One connection
holds a site lock. Read in key order from the start and skip mapped IDs.
A number cutoff could miss a newly visible issue in a gap. Commit each page
with its IDs and highest number. Skip finished projects. Trashing a project
also frees import records because ordinary deletion keeps the project row.

**Keep running projects private.** Filter grants in project_permissions so
both directions of the visibility check agree even when Default grants
everyone access. A temporary scheme could be edited or deleted. Server
administrators retain access. Publish Default, direct members with the
current default role (including inactive accounts), the active mapped lead
as Administrator and completion together. Otherwise the importing administrator
leads. Ignore Jira roles and report groups. Create a separate security scheme
with just the Administrator role on Restricted in Jira with the first secured
issue. A missing or changed restriction must stop publication.

**Match once per site.** Prefer saved IDs, then CSV and Jira email ignoring
case. Undo spreadsheet protection on names. Wait until the end for role actors
known only by ID. Leave existing accounts alone. Create inactive ordinary
accounts without passwords, using unique addresses at jira.invalid for missing
ones. Report the count and where to activate them.

**Share statuses by name and category.** Treat undefined as To Do. Shorten
to 60 characters and suffix conflicts with the project key and then a number.
Use Jira order, the first To Do as initial, and add a local To Do if needed.
Give each project its own numbered workflow named KEY: imported from Jira.
Every status has a global move. Extend the graph and bump its version with
any extra status found on a page.

**Write batches directly.** Use the usual number-based rank on the board.
Keep dates, reporter, assignee and labels, including inactive assignees.
Use the administrator for absent authors. Flatten summaries, join label
words with hyphens and apply the [type and priority rules](jira-import.md).
Keep unknown document nodes, replace mention IDs and drop unsafe link marks.
Flatten invalid documents with a note. Drop restricted comments and strip
comments and restricted work logs from originals. Keep edits and supported
history in date order with local IDs and original names. Description changes
carry no text. Read milliseconds and ISO dates. No events, mail or watches.

## What changes

Extend the command and J1 reader. Add jira_imports, jira_ids and
jira_originals. Project mappings cascade on deletion. Site mappings survive.
The demo reset already truncates dependent tables.

## Tests

Use the fake and PostgreSQL to compare API results for three viewers, check
privacy during and after import, cancel each request in turn, resume and
compare saved rows. Try two projects, conflicting names, keys and bad data.

## Left for later

Custom fields and sprints (J3), files and watches (J4), a page (J5), and
checking against a real Jira site (J6). No updates to finished projects.
