# Estimates implementation plan

[Design](../../designs/b7-estimates.md)

- [ ] `internal/server/estimates_test.go`: 401, 403, 404 and 400 for each operation; the
  setting; `estimation` in the configuration; reading, setting and clearing an
  estimate with its history; `12.5 + 0.1 + -2` is exactly `10.6`; hidden, missing and
  left-out issues; trash, restore and deletion; a field off the form and a required one.
- [ ] `api/operations.json` (B7) and `api/overlay.json`: `EstimateField {id, name}`,
  `EstimateSum {sum, missing}`, `Estimates {field, sums}`, `EstimationSettings {fieldId, fields}`,
  `BacklogEstimates {estimates?}`, and `BoardColumns.estimates`. Regenerate.
- [ ] The migration `*_estimates.sql`: `projects.estimate_field_id`, empty.
- [ ] `internal/issues/estimates.go`: `Estimate` and `SetEstimate` for one issue,
  `BacklogSums` by sprint. `internal/boards/estimates.go`: the setting, the operations and
  the sums of columns. `boards.go`: routes and configuration.
- [ ] `web/mock/estimates.ts` with its state, and examples in `web/mock/server.test.ts`.
- [ ] `web/src/boards`: `estimates.ts` for texts, `EstimatesPage.vue`, `EstimateDialog.vue`.
  Small edits in `BoardPage.vue`, `BoardCards.vue`, `SprintHeader.vue`, `moves.ts`, `router.ts`.
- [ ] Messages in the five files of `web/src/locales`.
- [ ] `web/e2e/estimates.spec.ts`: create and choose a field, sums after an edit and a
  move, keyboard only, a refused value, and three languages with axe at 320px.
- [ ] `CHANGELOG.md`, `docs/known-gaps.md`, `docs/compat/decisions.md`. All allowed checks.

## Review Focus

- `"value":"[]"`, `"1 2"`, `"1e400"`, 16 digits, a number instead of a text, a missing value.
- An issue of another project that the person can see. A hidden issue. A former key.
- A field that goes to the trash between reading the setting and saving an estimate.
- A status without a column, an empty column, no active sprint, no sprint at all.
- Sums that arrive late or not at all, and two moves in quick succession.
- Long field names and big numbers at 320px in either direction.
