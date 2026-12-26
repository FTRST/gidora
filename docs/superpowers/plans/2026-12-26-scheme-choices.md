# More choices for permission schemes

[Design](../../designs/p9-scheme-choices.md)

- [x] Write internal/server/scheme_choices_test.go and web/e2e/scheme-choices.spec.ts.
  Assert assignment on creation and import, 409 on deletion, field access
  before and after edits and trash, no new visibility, and accessible dialogs. Update the Delete assertion in web/e2e/schemes.spec.ts.
- [x] In the scheme_choices.sql migration under internal/store/migrations,
  protect a singleton default, pin imports and join people in issue_permissions.
  Update internal/jira/project.go and internal/server/trash_test.go for import records.
  Move the issue lock from internal/issues/issues.go to internal/access/access.go
  and update internal/issues/rank.go for the simpler lookup.
- [x] Extend api/overlay.json with setDefaultPermissionScheme, AccessReason.field
  and getFieldUsage.schemes. Regenerate. Update internal/schemes/{schemes,grants,security_write}.go,
  internal/fields/fields.go and the existing scheme route registration. Reject other field types.
- [x] Match the server in web/mock/{data,handlers,jira,fields,schemes,security,server.test}.ts.
  Update web/src/permissions/{SchemesPage,SchemePage,AccessReasons}.vue,
  schemes.ts, web/src/fields/FieldsPage.vue and web/src/locales/{en,de,fr,pt-BR,he}.json.
- [x] Update CHANGELOG.md, docs/compat/decisions.md and docs/known-gaps.md.
  Review the diff, run formatting, vet, builds and web checks. Leave tests to CI.

## Review Focus

- A default switch during import, a trashed project and a deleted old default.
- Conflicting holder IDs, empty lists, disabled fields, duplicate names.
- Self-grants, hidden issues, former members and security level members.
