# W7 Search for issues with files

[Issue 159](https://github.com/occupysaas/gidora/issues/159) · [Plan](../superpowers/plans/2026-12-26-search-files.md)

## Why

Find issues with supporting files or check which ones still need a file.

## Decisions

Use `attachments IS EMPTY` and `attachments IS NOT EMPTY`. Keep Q1's
`NULL` synonym for `EMPTY`. No other operator, sort or field alias.
The singular REST field name has no documented role here. As in F4,
a custom field with the same name remains available by ID.

Check for a row with a creation time on the visible issue. A join could
repeat issues with several files. Counting pieces would miss completed
zero-byte files and include unfinished uploads. The existing index on
issue ID serves the lookup. Search and count keep their outer VisibleIssue
check, including under OR and NOT.

Offer Any, With files and Without files in simple search. A checkbox
cannot express all three choices. Keep complex queries in the JQL editor.

## What changes

Extend the parser, SQL filter, mock and simple search controls. No new
route, migration or file data in results.

## Tests

Check incomplete, empty and multiple files, deletion, privacy, rejected
queries and switching filters with a sort. Check phone width and accessibility.

## Left for later

Searching by file name, type or contents.
