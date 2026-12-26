# Files on Create Implementation Plan

[Design](../../designs/w6-files-on-create.md)

- [x] In `web/e2e/files-on-create.spec.ts`, create with two files by keyboard.
  Hold and fail one POST, assert a close warning, one issue, a link and only
  one retry. Check limits, switching projects and axe at 320px.
- [x] Extract uploadLimit(), upload(issue, file, signal?) and shared display
  and drop helpers from `web/src/issues/IssueAttachments.vue` into
  `web/src/issues/attachments.ts`. Check size and count in `web/mock/handlers.ts`.
- [x] Add `web/src/issues/DraftFiles.vue` with a File[] model. In
  `web/src/issues/IssueDialog.vue` request project permission, guard submission,
  replace the saved form with progress and retry only failures.
- [x] In `web/src/ui/AppDialog.vue`, dismiss a pending discard question when
  an upload ends. Assert retry is available when it fails during the prompt.
- [x] Translate messages in `web/src/locales/{en,de,fr,pt-BR,he}.json`.
  Update `CHANGELOG.md`, `docs/known-gaps.md` and `docs/compat/decisions.md`.
- [x] Run formatting, vet, type, UI, locale and build checks. Leave suites to CI.

## Review Focus

- Late permission replies, disabled uploads, loss of access after creation.
- A file exactly at the limit, file 21 across picks, duplicate and long RTL names.
- Double submit, closing during upload, reopening before a response, stale retries.
