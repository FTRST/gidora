# Fields in each project

See [A20](../../designs/a20-field-schemes.md).

- [ ] Add internal/server/field_schemes_test.go and web/e2e/field-schemes.spec.ts.
  Assert 403 for management, 404 for hidden projects, rollback, type filtering,
  history and restored values. Check keyboard, width and accessibility.
- [ ] Select the 20 operations in api/operations.json and regenerate. Register
  fields.Associations and search.ReplaceOption in internal/server/server.go,
  internal/auth/oauth_scopes.go and internal/server/administration_test.go.
- [ ] Add internal/store/migrations/*_field_schemes.sql. Keep field_context
  and fields_everywhere consistent with internal/fields/where.go and
  internal/jira/fields.go. Guard edits in internal/fields/contexts.go.
- [ ] Implement internal/fields/associations.go and parameters.go, combine
  required flags in screens.go and reuse saveCustom in internal/{search,issues}/replace_option.go.
- [ ] Update web/mock/{handlers,contexts,screens,fieldSchemes,server.test}.ts,
  web/src/fields/{SettingsPage,FieldsPage,ProjectFields}.vue, people/AuditPage.vue
  and all five locales. Update CHANGELOG.md, docs/known-gaps.md and docs/compat/decisions.md.
- [ ] Run formatting, vet, builds, type, UI and locale checks. Review the diff.

## Review Focus

- Last restricted type removed, dormant context, trashed field or project.
- Mixed valid and missing IDs, oversized batches, zero characters and duplicates.
- A hidden issue, a disabled replacement, both choices already on one issue.
- A screen hiding a required field, a shared list over local settings and RTL names.
