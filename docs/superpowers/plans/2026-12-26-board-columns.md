# Board columns implementation plan

Goal: administrators of a project group statuses into columns and no issue goes missing.
See [S4](../../designs/s4-board-columns.md).

- [x] Migration 0021 and internal/boards/columns.go with GET and PUT. The board's
  configuration uses the same columns. Test in internal/server/board_columns_test.go.
- [x] web/src/boards/moves.ts: columns with several statuses, moves by their own ID.
  Test in moves.test.ts.
- [x] BoardCards.vue: ask on drop, show statuses in shared columns, name hidden issues.
- [x] ColumnsPage.vue, its route and translations. Test in web/e2e/board-columns.spec.ts.
- [x] Mock server, changelog, decisions and known gaps.

## Review Focus

1. A move whose ID differs from its target status.
2. Dropping while an earlier move of the same card is being saved.
3. Statuses that leave the workflow after the columns were chosen.
4. Issues in a status without a column.
