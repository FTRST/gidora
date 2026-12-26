# Manage custom fields implementation plan

[Design](../../designs/f2-manage-fields.md)

- [x] In internal/server/field_usage_test.go check 403 for members and outsiders,
  404 for unknown fields, one issue with two choices, trash search and the
  count after deleting a project. Add a GET example to web/mock/server.test.ts.
- [x] In web/e2e/fields.spec.ts exercise field and choice writes, ordering,
  refused deletion, typed confirmation, phone width and axe in en, de and he.
- [x] Add getFieldUsage returning {count} to api/overlay.json. In
  internal/fields/fields.go register it with the other admin routes and add
  getTrashedFieldsPaginated beside the search. Mirror both in
  web/mock/fields.ts.
- [x] Link from web/src/pages/AccountPage.vue and route in web/src/router.ts.
  In web/src/fields/ build FieldsPage.vue, ChoicesPage.vue and fields.ts
  for paged reads, dialogs and writes. Add messages in web/src/locales/
  en.json, de.json, fr.json, pt-BR.json and he.json.
- [x] Update docs/compat/decisions.md, docs/known-gaps.md and CHANGELOG.md.
  Run formatting, vet, builds, type and interface checks. Leave tests for CI.

## Review Focus

- Duplicate names, whitespace, long RTL text, disabled choices and stale IDs.
- Pages beyond 100, moves at either end, 200 fields and 1,000 choices.
- Failed or late counts, hidden projects, repeated clicks and DELETE returning 303.
