# Lower-case email addresses

[Design](../../designs/d1-lowercase-emails.md)

- [x] In internal/server/lowercase_emails_test.go upgrade an old database in both modes.
  Check every stored address, duplicate rejection, privacy, createUser and SCIM PATCH. Assert an index condition on users_email and no address in the audit changes.
- [x] In internal/store/migrations/*_lowercase_emails.sql add email_address,
  email_matches(email_address, text), triggers, checks and the unique index.
  Create new demo markers with the same rules in internal/demo/demo.go.
- [x] Update internal/auth/{auth,handlers,oidc,people,email,scim_users,sign_in_settings}.go,
  internal/users/users.go, internal/search/{resolve,suggest}.go and
  internal/notifications/email.go for database comparisons and text results.
- [x] Update internal/jira/{accounts,database,import,run}.go and web/mock/jira.ts
  for matching and preview. Update README.md, CHANGELOG.md and docs/compat/decisions.md.
  Review docs/known-gaps.md. Run formatting, vet, builds and web checks. Leave tests to CI.

## Review Focus

- A private extension schema, mixed case and text array inputs.
- Case-only changes during provider sync, zero bytes and hidden users.
- Duplicate demo markers, empty JSON, an old account collision and audit privacy.
