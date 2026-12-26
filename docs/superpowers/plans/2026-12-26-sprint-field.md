# Sprint field implementation plan

[Design](../../designs/b6-sprint-field.md)

- [x] In internal/server/sprint_field_test.go check POST /rest/api/3/issue
  with fields.sprint. Assert membership on creation, 404 for hidden and
  missing targets, 403 without scheduling, 400 for closed and malformed
  values and no gap after failures.
- [x] In web/e2e/sprint-field.spec.ts cover creation, changing project,
  moving back, stale choices, permissions, width and accessibility.
- [x] In internal/issues/issues.go and internal/issues/sprints.go use the locked grants and Place.target
  before inserting sprint_id. Match this in web/mock/handlers.ts.
- [x] Move openSprints from web/src/boards/BoardPage.vue into sprints.ts.
  In web/src/issues/useSprints.ts load choices by project ID. Use them in
  IssueDialog.vue and SprintField.vue, mounted in IssuePage.vue. Submit
  one issue per move and refresh after saving.
- [x] Update web/src/locales/{de,en,fr,he,pt-BR}.json, CHANGELOG.md,
  docs/known-gaps.md and docs/compat/decisions.md. Run formatting, vet,
  type, UI, locale and build checks. Leave suites to CI.

## Review Focus

- Zero (the board shortcut), negative IDs, strings and a sprint closed
  between selection and save.
- A later page of future sprints and late replies after switching projects.
- A long mixed-direction name, closed history and a finished issue with no list.
