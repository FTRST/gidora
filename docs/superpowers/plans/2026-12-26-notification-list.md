# Notification list implementation plan

[Design](../../designs/n3-notification-list.md)

## Tasks

- [x] Write web/e2e/notifications.spec.ts using controlled N2 replies.
  Assert grouped IDs, cursor and unread queries, the through ID, count
  timing, comment destination, recovery, width and axe results.
- [x] Add web/src/notifications/count.ts and NotificationBell.vue in that
  directory. Check retries and sign-out in web/src/notifications/count.test.ts.
  Share count and refresh() with the page. Add the icon in
  web/src/ui/AppIcon.vue and mount the link in web/src/App.vue.
- [x] Register /notifications in web/src/router.ts. Build
  web/src/notifications/NotificationsPage.vue with GidoraNotification
  rows, PUT {read} and POST {through}. Follow #comment-ID in
  web/src/issues/IssueComments.vue. Preserve the anchor on key changes in
  web/src/issues/IssuePage.vue.
- [x] Add messages in web/src/locales/{en,de,fr,pt-BR,he}.json. Update
  docs/compat/decisions.md, docs/known-gaps.md and CHANGELOG.md.
- [x] Review changes and run formatting, vet, type, UI, locale and build
  checks. Leave tests for Actions.

## Review Focus

- A slow count during sign-out, a hidden tab and repeated failures.
- A read row between two unread runs, or a run split by a cursor.
- A late event at 100 unread and a deleted event during a group write.
- A comment beyond the first page and long mixed-direction names at 320px.
