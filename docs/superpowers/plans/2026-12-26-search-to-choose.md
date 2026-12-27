# Search to choose implementation plan

[Design and file inventory](../../designs/u2-search-to-choose.md)

- [x] Start in web/src/ui/SearchInput.test.ts and web/e2e/search-to-choose.spec.ts.
  Assert focus, active option, reversed replies, failure, retry, validation,
  Escape, width and axe. Add choose to web/e2e/helpers.ts and migrate callers.
- [x] Add web/src/ui/SearchInput.vue and search.ts. Bind a string value to
  labelled options or an async search. Connect field.ts and AppDialog.vue
  for errors and unfinished input. Translate in web/src/locales/{en,de,fr,pt-BR,he,notes}.json.
- [x] Replace the controls in the design's Search column. Start with
  permissions/PersonPicker.vue, projects/ProjectMembers.vue, people/AuditPage.vue
  and issues/IssuePicker.vue. Check web/mock/groups.ts against the group picker.
- [x] Update CHANGELOG.md, docs/compat/decisions.md and docs/known-gaps.md.
  Check formatting, builds, vet, types, UI and catalogs. Suites run in CI.

## Review Focus

1. Hidden names, former actors, duplicate labels and excluded members.
2. Changed project or closed dialog during search, stale errors and blank text.
3. A disabled old choice, a field in another tab, composition and RTL scrolling.
