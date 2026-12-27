# A19 Screen operations

- [ ] In internal/server/screen_operations_test.go and internal/store/store_test.go check forbidden reads, tab uniqueness, assigned forms and migration of type and project choices.
- [ ] Add published IDs in api/operations.json and tab and assignment details in api/overlay.json. Regenerate. Classify writes in internal/server/administration_test.go.
- [ ] Add the screen_operations SQL migration, audit projections and scheme resolution in internal/fields/screens.go. Implement published handlers in internal/fields/operations.go and schemes.go. Update internal/issuetypes/types.go for deletion.
- [ ] Pass configuration through internal/issues/screens.go and web/src/issues/choices.ts. Add ScreenTabs.vue to CustomFields.vue and IssuePage.vue. Extend web/src/fields/ScreensPage.vue and web/mock/screens.ts, handlers.ts and server.test.ts.
- [ ] Check keyboard, width and accessibility in web/e2e/screen-tabs.spec.ts. Update locales, decisions, known gaps and changelog.

## Review Focus

Deleted projects, stale saves, removed types, trashed fields, duplicate IDs, zero characters, last tab, shared defaults, hidden required values and Hebrew arrows.
