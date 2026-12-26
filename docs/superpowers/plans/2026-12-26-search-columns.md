# Choose the columns of search results

[Design](../../designs/f9-search-columns.md)

## Tasks

- [ ] In `internal/server/filter_columns_test.go`, check saving, reading,
  resetting, an empty list, renaming, bad input, privacy and fields in the trash.
- [ ] Add `getColumns`, `setColumns` and `resetColumns` to
  `api/operations.json` and generate the contract.
- [ ] Add `columns text[]` to `filters` in a migration. Serve the operations
  in `internal/filters/columns.go`. `filters.Routes` takes `issues.SystemFields`,
  like `fields.Routes`.
- [ ] In `web/src/search/columns.test.ts`, check order, unknown, repeated and
  missing IDs, the limit and the default. Write `columns.ts`:
  `catalogue(fields)`, `resolve(ids, all)`, `standard(tree)`, `read(text)`.
- [ ] Add `ColumnChooser.vue` and `ColumnValue.vue`. Give `Results.vue` its
  columns, and `Filters.vue` the chosen and saved ones.
- [ ] Answer the operations in `web/mock/handlers.ts` with an example of each
  in `web/mock/server.test.ts`.
- [ ] In `web/e2e/search-columns.spec.ts`, choose, reorder, reload, save, and
  check width and accessibility.
- [ ] Texts in all five languages, `docs/compat/decisions.md`,
  `docs/known-gaps.md` and `CHANGELOG.md`. Run the allowed checks.

## Review Focus

- Another person's filter must answer exactly like a missing one.
- A trashed field must show neither its name nor its values.
- Columns must survive a change of the query, the sort and Clear search.
- An unfinished JQL text must survive a change of the columns.
- The query is saved and the columns are not: what the page says and offers.
- Blocked browser storage, and an unknown value in it.
