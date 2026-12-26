# Notification events implementation plan

[Design](../../designs/n2-notification-events.md)

- [x] In internal/server/notifications_test.go and web/mock/server.test.ts
  check recipients, current issue details, hidden counts, 404s, read state,
  rollback, deletion, retention and stable pages.
- [x] Add notifications.sql under internal/store/migrations with the usual
  numeric prefix. Index recipient and time, unread rows, expiry and cascades.
- [x] Call notifications.Send(ctx, tx, actor, issueID, event) after watching
  in internal/issues/issues.go and internal/comments/comments.go. Return the
  history ID from internal/issues/history.go. Keep history alone silent.
- [x] Define the four operations in api/overlay.json. Implement Send and
  Routes in internal/notifications/notifications.go and register Routes in
  internal/server/server.go. Scope both read updates like the list.
- [x] Load overlay paths in web/mock/contract.ts. Add Ada's data in
  web/mock/data.ts and connect web/mock/notifications.ts to web/mock/handlers.ts.
- [x] Update CHANGELOG.md, docs/known-gaps.md and docs/compat/decisions.md.
  Run formatting, vet, builds and web checks. Leave tests for Actions.

## Review Focus

- Two writers assign the same person. Only the first change counts.
- An assignee also watches. One mixed save gives them one assignment.
- A removed viewer returns. Hidden events stay unread and missed events stay absent.
- Equal times, deleted cursors, malformed IDs and a newer unread event.
- A deleted comment and a failed write leave no notification.
