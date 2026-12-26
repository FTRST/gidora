# Column limits implementation plan

[Design](../../designs/s11-column-limits.md)

- [ ] In `internal/server/column_limits_test.go` assert 404, 403, 400, stale
  409, old JSON, reset, published limits and visible counts across sprints.
  In `web/e2e/column-limits.spec.ts` check field errors, save, moves across
  both bounds, truncated pages and axe at phone width.
- [ ] Add optional integer min and max to BoardColumn and counts by status to
  BoardColumns in `api/overlay.json`. Regenerate the contract and both clients.
- [ ] In `internal/boards/columns.go` check, store and compare both values and
  count visible cards. In `internal/boards/boards.go` return the published
  bounds and constraintType. Match in `web/mock/data.ts` and `web/mock/handlers.ts`.
- [ ] In `web/src/boards/ColumnsPage.vue` validate the two fields. Pass limits
  and unloaded counts through `BoardPage.vue` and `moves.ts` to `BoardCards.vue`.
  Update the board fixture in `web/e2e/statuses.spec.ts` and messages in
  `web/src/locales/{en,de,fr,pt-BR,he}.json`.
- [ ] Update `CHANGELOG.md`, `docs/known-gaps.md` and `docs/compat/decisions.md`.
  Run formatting, vet, type, UI and locale checks and both builds. Tests run in CI.

## Review Focus

- Zero versus omitted, equal or reversed bounds, fractions and overflow.
- A stale save after only a limit changed. A move while editing.
- Private issues, no active sprint, grouped statuses and cards past the cap.
- Empty columns, failed moves and long labels at 320px in either direction.
