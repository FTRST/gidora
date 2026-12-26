# W6 Files while creating an issue

[Issue 158](https://github.com/occupysaas/gidora/issues/158) · [Plan](../superpowers/plans/2026-12-26-files-on-create.md)

## Why

People can include evidence while writing an issue and see which files still need attention.

## Decisions

- Keep files in the browser until creation succeeds. Uploading earlier would
  leave files without an owner and need cleanup on the server.
- Ask for CREATE_ATTACHMENTS with the project permissions and read the same
  upload settings as the issue page. Issue-specific grants can only be checked
  once the issue exists. Keep selections across project changes. If uploads
  are unavailable, require removal or a different project so nothing is
  silently left out.
- Accept picks and drops up to the server size limit and 20 files in total.
  Refuse individual excess files so the others stay selected. Show names,
  sizes and a remove action. A file alone counts as an unsaved change.
- Send one file at a time in selection order. A batch would lose every file
  on one error. Use the returned issue ID because project keys can be
  reused after deletion. Show the current name and continue after failures.
- Replace the form with the created issue link and upload status. Retry only
  failed files or finish by opening the issue. Warn on leaving during upload,
  then allow closing without a warning. Closing clears the selection and
  stops further requests. The dialog has no Create another action.

## What changes

Share file handling with the issue page. Use the existing create and attachment
operations. Match the mock's limits to the server. No database or API changes.

## Tests

Cover keyboard use, limits, permissions, partial failure, retry, leaving during
upload and accessible narrow layouts in English, German and Hebrew.

## Left for later

Clipboard images (the issue page has no paste action), files in comments and
resuming an interrupted upload after leaving the dialog.
