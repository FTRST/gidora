# Notification settings implementation plan

[Design](../../designs/n6-notification-settings.md)

- [x] Write internal/server/notification_settings_test.go.
- [x] Add the migration, the operations in api/overlay.json and
  internal/notifications/settings.go. Use the choices in `Send` and `message`.
- [x] Add web/src/account/NotificationSettings.vue, the mock, five translations
  and web/e2e/notification-settings.spec.ts. Update the documents.

## Review Focus

- A person who is assigned and mentioned in one change, with either turned off.
- An edit that mentions someone who turned mentions off.
- A client that sends one choice, an unknown event or an unknown value.
- A server without email, where the saved choice is about email.
