# Line up controls

[Design](../../designs/u1-line-up-controls.md)

## Review Focus

- German at 320 and 768 pixels, Hebrew in reverse order, and a two-line action.
- An error on only one field, a hint on another and several lines of icons.
- Hidden dialogs, independent cards, a long sort heading and an open menu.

## Tasks

- [ ] In web/e2e/helpers.ts add checkPage(page) for the existing axe calls in
  web/e2e/*.spec.ts. In web/e2e/alignment.ts compare visible boxes in the
  same group. In web/e2e/form-rows.spec.ts and web/e2e/alignment.spec.ts
  check errors, wrapping and a failure for a shifted or taller neighbour.
- [ ] Cover direct flex and grid siblings in web/scripts/checks.test.mjs.
  Parse templates in web/scripts/check-ui.mjs. Accept vertical stacks.
- [ ] In web/src/ui/FormRow.vue, FormActions.vue and FormField.vue keep
  three tracks and add a compact toolbar for web/src/richtext/RichTextEditor.vue.
  Keep icon wrappers flush in web/src/ui/ChoiceMenu.vue and
  web/src/notifications/NotificationBell.vue. Bound text in web/src/ui/AppButton.vue.
- [ ] Align web/src/search/Results.vue sort buttons, wrap actions in
  web/src/workflows/Schemes.vue and web/src/issues/IssueChildren.vue and
  allow web/src/issues/ScreenTabs.vue to wrap. Check for overflow.
- [ ] Update docs/ui-ux.md, docs/compat/decisions.md and CHANGELOG.md.
  Review docs/known-gaps.md. Run formatting, vet, type, UI and locale checks
  and both builds. Leave tests to Actions.
