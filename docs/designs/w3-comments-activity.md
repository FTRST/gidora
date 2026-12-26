# W3: Comments and activity

Issue: [#8](https://github.com/occupysaas/gidora/issues/8)

## Decisions

**What the history records:** every change to the summary, description, type,
status, priority, assignee, labels, due date and reporter. One save is one entry
with all its fields, written in the same transaction, and only for values that
really changed. Names are kept as they were at that time. For a description it
only says that it changed. Creating the issue isn't an entry. The page shows it
from the issue itself. Issues from before this have no older history.

**Who may do what, until P2.** Everyone who can see an issue can read and add
comments. Only the author edits a comment. The author, the project lead and
administrators delete it.

**Comments are documents** like descriptions and go through the same check.
Limits on who can see a comment don't exist, so asking for one is refused.

**Order.** Comments and history run from the oldest to the newest, 50 at a time.
Both are numbered while their issue is locked, so the order of the numbers is
the order in time.

**On the page** they are one section with two views. The history has
`?activity=history` in the address. On a wide window the section is below the
description. On a phone it comes last, so that a long discussion doesn't push
the details away. Screen readers and the Tab key still reach it before the
details there.

**The editor for a new comment opens with a button** at the end of the list. Its
tools take much room on a phone. It stays open while looking at the history.

## For later items

- B2: call `issues.Record` in the transaction that changes the status, with the
  issue locked: `Change{Field: "status", From: "1", FromText: "To Do", To: "2",
  ToText: "In Progress"}`. The page already shows it.
- `issues.Find` finds and locks an issue for other packages.
- `ServeMux` refuses a `GET` pattern of the form `issue/{issueIdOrKey}/word/{id}`,
  because it overlaps with `createmeta`. See `Routes` in `internal/comments`.

## Left for later

- Mentions and notifications.
- Links to a single comment.
- Old versions of descriptions and comments.
