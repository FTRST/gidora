# Q1: JQL parser

Issue: [#14](https://github.com/occupysaas/gidora/issues/14)

## Decisions

**Fields and operators for 0.1.0.** Names ignore case. The tree uses the
first spelling of each field. A comparison means `=`, `!=`, `IN` or `NOT IN`.
Ranges add `<`, `<=`, `>` and `>=`. An empty check uses `IS` or `IS NOT`
with `EMPTY` or `NULL`.

| Fields (aliases in brackets) | Operators |
| --- | --- |
| project, type (issuetype), status, statusCategory | Comparisons |
| key (issuekey, issue, id), created, updated | Comparisons and ranges |
| priority, duedate (due) | Comparisons, ranges and empty checks |
| resolution, assignee, reporter, labels | Comparisons and empty checks |
| summary, text (summary and description) | `~` and `!~` |
| description | `~`, `!~` and empty checks |

**NOT binds before AND, then OR.** Parentheses change the order. A query
can omit the filter, the sort or both. The printer spells out the sort
direction and quotes text so a literal like "EMPTY" stays a literal.

**Values keep their spelling** after unescaping. Date fields accept calendar
dates with an optional time, or a relative number of weeks, days, hours or
minutes. Only assignee and reporter accept `currentUser()`. Positions start at
line 1, column 1 and count Unicode characters.

## Left for later

- Q2 runs the query, applies the viewer's time zone and permissions, and
  resolves project keys, including former keys, with `project_with_key`.
- History, custom fields and other functions.
