# Create and edit in dialogs everywhere

[Design](../../designs/u4-edit-in-dialogs.md)

## Review Focus

- The focus after saving, also when the button that opened the dialog is gone.
- A failed save with the mistake in the other tab, and a second failed save.
- Opening a dialog again after giving changes up: it starts from the saved values.
- Board columns that someone else changed meanwhile, in the open dialog.
- Changing a project's key, which changes the address of the page.

## Tasks

- [ ] In web/src/account, web/src/boards, web/src/fields, web/src/people,
  web/src/permissions and web/src/projects convert the pages in the design's table.
  Show values in a `dl`. Render the form only while the dialog is open.
- [ ] Give the dialogs of web/src/boards/ColumnsPage.vue,
  web/src/people/SignInSettings.vue and web/src/permissions/SecurityPage.vue tabs with
  errors.
- [ ] Add messages to all five web/src/locales files and notes for short ones.
  Remove `security.save`.
- [ ] In web/scripts/check-ui.mjs refuse forms outside dialogs, with a list of
  exceptions. Test it in web/scripts/checks.test.mjs.
- [ ] Update the tests of each page. Add web/e2e/edit-in-dialogs.spec.ts.
- [ ] Update docs/ui-ux.md, docs/compat/decisions.md, docs/single-sign-on.md, README.md
  and CHANGELOG.md. Run the type, UI and locale checks and the build.
