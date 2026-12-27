# Board operations implementation plan

[Design](../../designs/a25-board-operations.md)

- [ ] Add internal/server/board_operations_test.go and web/e2e/quick-filters.spec.ts.
  Check 404 for outsiders, 403 for members changing settings, 400 for bad JQL,
  intersections, rank, totals, shared links and keyboard actions.
- [ ] Extend api/operations.json and api/overlay.json. Generate clients.
  Add scopes in internal/auth/oauth_scopes.go and classify writes in
  internal/server/administration_test.go.
- [ ] Add board sources and quick filters in the board operations migration.
  Update internal/boards/manage.go and boards.go. Register operations.go and
  quick.go in internal/server/server.go. Use internal/search/filter.go for
  combined conditions and internal/issues/issues.go and rank.go for counts and moves.
- [ ] Mirror operations in web/mock/boards.ts, handlers.ts and server.test.ts.
  In web/src/boards add QuickFilters.vue to BoardsPage.vue and pass selected
  IDs through BoardPage.vue to card reads. Show both counts in BoardCards.vue.
  Update web/src/people/AuditPage.vue and web/src/locales/{en,de,fr,pt-BR,he}.json.
- [ ] Update CHANGELOG.md, docs/known-gaps.md and docs/compat/decisions.md.
  Run formatting, vet, builds, types, UI and locale checks. Leave tests for CI.

## Review Focus

- Two additions at 19, stale IDs and a filter from a different board.
- Hidden issue, archived parent, deleted custom field and a private filter.
- OR inside AND, currentUser(), page boundaries, empty columns and rank anchors.
- Former keys, mixed project moves, NUL, long RTL labels and lost focus.
