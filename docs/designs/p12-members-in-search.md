# P12 Search by group

[Issue 144](https://github.com/occupysaas/gidora/issues/144) · [Plan](../superpowers/plans/2026-12-26-members-in-search.md)

## Why

An administrator can find a team's work without keeping a list of account
IDs in a filter. A search could also disclose who belongs to a group.

## Decisions

Follow P5. Check the caller's right to see group members before looking up
any names, even for warn, none and filter saves. Give everyone except server
administrators the same JQL error. A filter stores text. Running it checks
the current viewer again. Administrators get the usual value validation
for missing groups, so they can still save a query before a group exists.

Use one group name as the whole operand of IN or NOT IN on assignee,
reporter, watcher or either custom people type. Accept ordinary JQL literals
and print the name in double quotes. Return a function with one argument in
the parse tree. Match names exactly as the group member API does. Only
uniqueness ignores case. Treat even a UUID as a name because support for
group IDs is uncertain.

Resolve names in the search snapshot. Read group_people in the issue query
so built-in groups and inactive accounts follow P5 without a list limit.
Keep VisibleIssue and watcher_ids. A negative needs a populated field
with no matching person, even for an empty group.

## What changes

Extend the parser, search, filter validation and mock. No migration or new
route. Search already accepts JQL and has no function list.

## Tests

Check printing, invalid calls, parse modes, private filters, members and
outsiders, built-ins, lost watcher access, inactive accounts and empty fields.

## Left for later

Nested groups and mixed lists. There is no creator field, match operation,
board JQL or filter sharing here. Future callers must use the viewer's rights.
