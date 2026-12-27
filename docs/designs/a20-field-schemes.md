# A20 Fields in each project

## Why

An administrator needs to see where a field is used and give several projects the same fields.

## Decisions

Today F8 chooses a project's context before testing the type. A local choice
blocks fallback. SQL field_context, fields_everywhere and fields.Exists guard
values, JQL, sorting, totals, grants and estimates. ReadUses supplies defaults,
choices, edits and actions. Import checks for all types. visible_contexts protects
choice names. Trash suspends a definition. A5 limits the types a project offers.
A19 picks an operation screen by type, or a move names one. Form filters missing
fields, components and versions and checkScreen enforces its required flags.
Screens do not hide API values.

Keep F8. Moving every project to a stored copy would break inheritance on the
next context edit. The default list is a view of general contexts. A project
with local contexts has a read-only view (negative project ID) including its
fallbacks. Edit those through F8. Refuse to assign a shared list over local
choices or add local choices over an assignment.

An explicit list is another scope in F8. It selects the general choices and
default with its own type list. Only this scope applies to assigned projects.
Never guess which private choices to share. Keep unused general settings when
removing a field from the default list. Protect settings in use from deletion
or reassignment. No migration of existing settings or values. Keep the fast
path for fields present everywhere. Check statement counts by tracing Form,
ReadUses and Exists and their SQL calls before and after.

Keep system fields fixed. Removing one would also change boards, import,
rules and reports. On forms offering a custom field, either the form or the
shared list can require it. A type override replaces only the shared setting.
Keep partial edits and defaults. Show the source on the project list.
Descriptions are plain text. Reject renderer changes.

Only administrators manage or inspect lists. Project fields need visibility.
Lock named projects in ID order before screen_revision, then field definitions
in ID order. Use its revision like published screens, serialize each batch and
record it once inside the transaction. Option replacement takes project locks,
the screen lock, issues by ID and then the field. Use normal custom history.
A14 commits each issue separately. Limit one atomic replacement to 100 live
issues instead. Use the same JQL selection as search. Refuse an explicit blank query.

## What changes

Add shared lists, project assignments, context links and parameters. Resolve
scope in SQL. Add the published operations, mock and two views on field pages.

## Tests

Exercise private projects, invalid batches, context conflicts, type restrictions,
defaults, required fields, hidden values and their return, replacement history
and narrow keyboard layouts in three languages.

## Left for later

Renderer selection, background replacement and a visual editor for
named lists. Keep the existing settings and form editors.
