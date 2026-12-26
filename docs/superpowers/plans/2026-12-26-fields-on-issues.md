# Fields on issues implementation plan

Goal: use every F1 field in the issue page and both forms.

- [x] Start with web/e2e/custom-fields.spec.ts. Create fields through the API
  and isolate large fixtures to the page. Assert saved values, sparse writes,
  error focus, saved names, read-only access, width and axe results.
- [x] In web/src/issues/choices.ts return custom definitions with Lists and
  page through create metadata. Preserve numeric input in useIssue.ts and
  customFields.ts. Convert drafts to fields by key, validating before saving.
  Check precision and range in web/src/issues/customFields.test.ts.
- [x] In web/src/issues/CustomControl.vue share controls between CustomField.vue
  and CustomFields.vue. Extend web/src/ui/{FormField,InlineEdit,SelectInput}.vue
  for bidirectional labels and unavailable options.
- [x] Wire IssuePage.vue, IssueDialog.vue and IssueHistory.vue in web/src/issues.
  Load metadata in web/src/issues/useIssueMetadata.ts.
  Share one edit response and include custom drafts in dirty and refused fields.
- [x] Translate web/src/locales/{en,de,fr,pt-BR,he}.json. Update CHANGELOG.md,
  docs/known-gaps.md and docs/compat/decisions.md. Run formatting, vet, type,
  UI and locale checks and both builds. Leave test execution to Actions.

## Review Focus

- Zero, tiny exponents, a sixteenth digit, decimal commas and blank input.
- Duplicate names, long Hebrew labels, disabled selections and former members.
- Late metadata after navigation, project changes, missing permission, and
  edits to other fields while the dialog is open.
