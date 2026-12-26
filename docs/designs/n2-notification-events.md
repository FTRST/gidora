# N2 Notifications in the server

[Issue 85](https://github.com/occupysaas/gidora/issues/85) · [Plan](../superpowers/plans/2026-12-26-notification-events.md)

## Why

People need to hear about work assigned to them and changes to issues they
watch. Losing access to a project must hide even its unread count.

## Decisions

- A new assignee gets an assignment even on creation or after opting out of
  watching. Status changes and new comments go to watchers. Skip the actor,
  inactive accounts and people without access. Assignment wins on a mixed
  save. The transition API still refuses field edits. Other edits, board
  moves and administrative workflow changes stay quiet.
- Insert once after automatic watching in the same transaction. A queue
  would need retries and could see a different set of watchers. Keep one
  row per recipient and event. N3 groups unread rows by issue as pages
  arrive. Grouping in SQL would make a group's position change mid-page.
- Store references only. Creation has no history entry. Read status names
  from history so later renames preserve the change. Return the current
  issue key and summary, actor ID and name, and only the ID of a comment.
  Cascade deletions. Check project access on every operation so restoring
  access brings back unexpired rows. Start empty on upgrade.
- Order by creation time then ID, newest first. A cursor holds both values
  so deleting its row or adding newer ones cannot shift the next page.
  Return 50 by default, at most 100. Count unread events up to 100.
  Mark through a visible notification ID inclusively using that same order.
  A timestamp alone could mark a later arrival with the same time.
- Hide rows after 90 days. On delivery delete up to 100 expired rows in
  projects visible to the actor. Quiet projects may keep hidden rows until
  activity resumes. This avoids a scheduled job.

## What changes

Add a table and four signed-in operations under /rest/gidora/1/notifications.
GET accepts cursor, maxResults and unread and returns values and an optional
nextCursor. GET /count returns count. PUT /{id} takes a read boolean.
POST /read takes through, a string ID. Both writes return 204.
The mock uses the overlay directly until the client types are regenerated.

## Tests

Check each recipient, silent changes, rollback, concurrent edits, access
loss and return, deletion, expiry, bad requests, paging and read boundaries.

## Left for later

N3 shows and groups the list. Preferences, email and mentions come later.
