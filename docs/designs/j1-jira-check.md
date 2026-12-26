# J1: Read a Jira site and report

[Issue 126](https://github.com/occupysaas/gidora/issues/126) · [Import design](jira-import.md)

## Why

Before moving a project, an administrator needs to know which records will
change, which addresses to fill in and whether the project key is free.

## Usage

```sh
gidora import-jira -site "$SITE" -email "$EMAIL" -project SHOP -check -people people.csv
```

Use the HTTPS address of your Jira Cloud site. Repeat `-project` for more
projects. Enter the API token at the hidden prompt or supply one line on
standard input. Omit `-people` to skip the file. Keep the file private and
fill in blank email cells between runs. Leave the header and account IDs
alone. Set `GIDORA_DATABASE_URL` for the optional comparisons.

## Decisions

**Read one page at a time.** A whole export could take more memory than the
server has. Call back with each page of issues in key order, keeping their
original JSON for J2. Search for up to 50 project keys at once. Fetch
changes in batches for that page and follow both sets of tokens.
Keep history dates as raw JSON because the bulk example
uses a number and the schema specifies a string. Read comments
separately only for incomplete pages. Keep counts, five distinct example keys per finding, field and status definitions
and one entry per person. Keep people across projects so a later
address can fill a gap.

**Use a small client.** These are calls to Jira Cloud, outside Gidora's own
contract. Use the platform v3 description for serverInfo, myself, project
search and details, statuses, roles and actors, fields, approximate count,
JQL search, comments and bulk changelogs. Use the Software description for
boards and sprints. Only the count and bulk histories need POST. Build paths
locally and refuse redirects, including ones to the same host. Only tests can
use HTTP on loopback. One request at a time limits pressure on Jira. Allow
60 seconds and 32 MiB per answer. Try four times on transport failures,
429 and server errors. Wait 1, 2 and 4 seconds unless Retry-After gives
seconds or a date, up to five minutes. Cancellation interrupts the wait.

**Report visible records.** Count field values and history items by supported
kind. Count sprint appearances on Scrum boards. Warn about hidden records,
groups and missing access to roles or boards. Keep restricted comments out
of the text counts. Count unsafe links with the issue validator. Report other
invalid documents separately. Use the mapping table in the import design.

**Keep edits.** Read the optional CSV by Jira account ID. Preserve other rows
and filled names and addresses. Use the latest known activity, leaving it
blank for role actors whose activity is unknown. Guard formula prefixes.
Write a temporary file beside it with mode 0600. Before renaming it, check
for changes to the file identity, size and modification time.

**No server required.** Read the token like a password. Only compare with
Gidora when a database is configured. Check the exact migration list without
running migrations. Use an active server administrator for key visibility.
Report unknown availability without one. Compare account addresses and
status names ignoring case. Print matches
by Jira account ID so the report needn't list addresses.

## What changes

Add the command, internal/jira and a reusable fake. Share field kind lookup,
document checks and the store's migration list. No routes or schema changes.

## Tests

Exercise paging, mapping, private data, malformed replies, retries, cancellation,
CSV round trips, command errors and read-only comparisons in PostgreSQL.

## Left for later

J2 writes records and settles status conflicts. J3 chooses boards and maps
fields. J4 reads files and watchers and handles file redirects. No Data Center.
