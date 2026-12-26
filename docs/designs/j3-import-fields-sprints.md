# J3: Import custom fields and sprints

[Issue 128](https://github.com/occupysaas/gidora/issues/128) · [Import design](jira-import.md)

## Why

Teams need to search their own fields and see the current sprint after moving.
An issue can have passed through several sprints on different boards.

## Decisions

**Share fields only when used.** Creating the whole catalogue would fill the
Default screen and use up the 200 fields. On the first page with a value or
history, use the site's saved ID, then the oldest active match by name
ignoring case and kind together. Number conflicting names from 2. New fields
have empty descriptions and go on Default. Field names and choices are
global, even when first used on a restricted issue. Review them before import.

**Keep the value with the issue.** Use the public platform type keys, including
radio buttons as select and checkboxes as multiselect. Append choices in
encounter order, matching without case and keeping disabled choices disabled.
Use account mappings, the description converter, plain dates and the API's
decimal limits. Report shortening, duplicates and values outside the limits.
Leave cascading choices and unknown types in the original. Date-times came with
[F7](f7-date-time-fields.md).
If two values map to one field keep the first in field ID order. Keep changes
in their original entry with local field and choice or person IDs where known.
Keep display text when a list is ambiguous. Omit document bodies.

**Publish sprints together.** A later page can introduce a newer active sprint.
Read the project's Scrum boards outside the transaction. Use the Greenhopper
sprint field in saved originals for membership, so retries include earlier
pages. Keep each referenced board sprint once per project. Ignore inaccessible
boards with a warning. Keep the latest start active (lowest Jira ID on ties),
move other active sprints to future and report it. Prefer active membership,
then the first future in issue order. Keep every closed membership, using
today's status category for finished and the end for a missing completion.
Leave missing dates empty. B4 derives the backlog and excludes work finished
in closed sprints. Leave in_backlog false for the original board position.

## What changes

Share catalogue reads between check and import. Save fields in the page
transaction and sprints in the publication transaction. No schema or API change.

## Tests

Compare rows after every interruption. Check search, history, board visibility,
conflicting names, disabled choices, precision and competing active sprints.

## Left for later

Field contexts, sprint change history, multiple boards and parallel sprints.
