# F4 Search by custom fields

[Issue 81](https://github.com/occupysaas/gidora/issues/81) · [Plan](../superpowers/plans/2026-12-26-search-fields.md)

## Why

A team that records estimates or reviewers needs to find and order its work
without exporting the issues.

## Decisions

Read active definitions once in the search snapshot. A process cache could
miss a rename or a removal. Use the same parser for filter saves and a whole
parse batch. Keep the original saved query. Resolve names ignoring case, with
built-ins and aliases first. Reserve numeric cf references and API keys.
Report all matching IDs on a tie. Print and return the unambiguous cf form
so controls can preserve a sort even when names contain spaces.

Use whole words for both text types. A document without plain text is empty
as for descriptions. Compare decimals exactly. Accept signed exponents
of up to three digits to cover stored values and keep the cast within
PostgreSQL's numeric limits. Dates use due date rules and people use
assignee lookups. Match choices by ID before label,
including disabled choices still on issues. A list matches any entry.
A negative needs a value and no matching entry. Joining every matching row
would duplicate issues and change counts, so test for existence instead.
Keep the outer project visibility check for every expression and cursor.

Sort single values by their stored value, except choices by position. Use
the same expression for the cursor. Keep empty values last and issue ID
as the final tie breaker. A list has no single sort key and a document
can be large, so refuse both.

At 100,000 issues with 30 filled fields there are at least three million
value rows. F1's partial B-trees start with field and typed value, then
issue ID. They serve number and date ranges and equality, and choice and
person equality. The primary key serves presence and sort probes by issue
and field. Sorting still needs a sort over visible matches. Use the existing
document GIN index and add the same word prefix index for short text.
The short text B-tree cannot find a word in the middle. Check full words
after the prefix test. Common words and negatives may still scan many rows.

## What changes

Extend JQL, search, filters and the mock. Walk the parse tree in query order,
then the sort, to display the first five distinct custom fields. Request only
those extra values. Reuse issue formatting. Offer sorting in the table
headings where possible. Show labels under the issue link on small screens
so document links remain separate.
No new API operation.

## Tests

Cover all eight types, invalid operators, hidden issues and people, duplicate
names, trash, parse batches, saved queries, ties and missing values across
pages. Check results in both directions at desktop and phone widths.

## Left for later

Suggestions, a column chooser and project-specific field contexts.
