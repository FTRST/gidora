# Move your own cards

[Design](../../designs/p10-move-own-cards.md)

## Tasks

- [x] In `internal/server/move_own_cards_test.go`, check the exact visible
  IDs for both holders, either and neither. Check project grants omit IDs,
  hidden work stays private and a transition succeeds while ranking gets 403.
- [x] In `web/e2e/move-own-cards.spec.ts`, exercise pointer and keyboard
  moves, refusal, unchanged order, hidden controls and axe at 320px.
  Check restricted workflow choices in `web/e2e/conditions.spec.ts`.
- [x] Add `BoardColumns.transitionIssueIds?: string[]` to `api/overlay.json`
  and regenerate. Filter the aggregate in `internal/boards/columns.go`
  and match it in `web/mock/handlers.ts`.
- [x] In `web/src/boards/BoardPage.vue` read and refresh grants. Gate each
  card and destination in `BoardCards.vue`. Keep rank in `moves.ts` and
  hide position feedback in `BoardCards.vue` without scheduling.
- [x] Update `docs/compat/decisions.md`, `docs/known-gaps.md` and
  `CHANGELOG.md`. Run formatting, vet, type, UI, locale and build checks.

## Review Focus

- Duplicate grants, private levels, backlog and future sprint IDs.
- Same column drops, grouped statuses and empty workflow choices.
- Reassignment during a move, stale refresh after switching projects,
  queued moves and saved transitions followed by failed ranks.
