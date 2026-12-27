# A large dialog with tabs

[Design](../../designs/u3-large-dialog.md)

## Review Focus

- Escape in a clean inner dialog while the outer one has changes, and the reverse.
- A failed save twice in a row, with the error in a tab that isn't open.
- Keep editing after changing the tab while the question is open.
- Tab names with spaces, the same name in two tab lists, and tabs inside tabs.
- 320 pixels in German with an error, a window below 480 pixels, and Hebrew.

## Tasks

- [ ] In web/src/ui/tabs.ts add `Tab { key, label, error? }` and
  `useTabs(tabs, selected)`, which provides the ID, tabs and active key to
  web/src/ui/TabList.vue (`label`) and web/src/ui/TabPanel.vue (`tab`). Use
  them in web/src/issues/ScreenTabs.vue. web/e2e/screen-tabs.spec.ts stays as it is.
- [ ] In web/src/ui/AppDialog.vue add `large`, `tabs` and `v-model:tab`. Look for
  the first field only among visible ones. Ignore events of an inner dialog.
- [ ] In web/src/app/focus.ts let `focusError` open the tabs around the field.
- [ ] In web/src/ui/AppDialog.test.ts assert focus, tab order, mirrored keys,
  kept entries, the first tab with an error, and that Escape, `cancel` and
  `close` of the inner dialog leave the outer one alone.
- [ ] Show it in web/src/pages/ComponentsPage.vue with new messages in all five
  web/src/locales files. Render its form only while open, because
  web/e2e/form-rows.spec.ts finds fields on the whole page.
- [ ] In web/e2e/large-dialog.spec.ts check the design's list on desktop and phone.
- [ ] Update docs/ui-ux.md, docs/compat/decisions.md and CHANGELOG.md. Review
  docs/known-gaps.md. Run the type, UI and locale checks and the build.
