# Notification schemes: plan

Design: [A21](../../designs/a21-notification-schemes.md)

1. **Contract.** `api/operations.json`, `api/overlay.json`, `api/extract.mjs`: eleven operations, the kinds `update` and
   `message`, `event`, and `version` and `default` of a scheme. Generate the types.
2. **Database.** Schemes, lines, `projects.notification_scheme_id`, new columns and constraints of
   `notifications`, `message_usage`. Assert: a database with projects and notifications updates, and every project
   has the default scheme.
3. **Sending.** `internal/notifications/recipients.go`, `notifications.go`, `email.go`, `alerts.go`, and the callers in
   `internal/issues` and `internal/comments`. Assert in `internal/server/notification_schemes_test.go`:
   - each event tells the people of its line, once, with the right kind, and never the actor
   - an assignment beats an update, and turning a kind off reveals the next one
   - 100 people through roles and groups are told, and with 101 nobody is, but a person named directly is
   - private issues, comments and work entries tell only their readers, and later limits remove what others heard
4. **Schemes.** `internal/schemes/notifications.go`, `internal/projects/projects.go`, `internal/trash/trash.go`. Assert: 403
   for others, 404 for people who manage no project with the scheme, 409 for an old version, 400 for unknown events
   and recipients, for the default and for a scheme in use, also in the trash.
5. **Messages.** `internal/issues/tell.go`. Assert: 204 whoever can see it, nothing for whoever can't, 403 without the
   permission to comment, 404 for a hidden issue, 400 for bad recipients, and 429 after 30 messages.
6. **Mock server.** `web/mock/notificationSchemes.ts`, `recipients.ts`, `notifications.ts`, with an example of each operation.
7. **Pages.** `web/src/notifications/`, `web/src/issues/TellPeople.vue`, settings, routes and texts in five languages. Assert in
   `web/e2e/notification-schemes.spec.ts`: create, add, remove, delete, a conflict, a project's scheme, a message,
   320 pixels in German and Hebrew, and axe.
8. **Documents.** `docs/notifications.md`, `docs/known-gaps.md`, `docs/compat/decisions.md`, `CHANGELOG.md`.

## Review Focus

- Whether anyone can hear of an issue, comment or work entry that they can't see, also through `updated`.
- Whether an answer, an error or a limit tells the sender who can see an issue.
- Whether the default scheme changes anything for existing projects.
- The order of locks between a scheme, a project and the deletion of a group.
