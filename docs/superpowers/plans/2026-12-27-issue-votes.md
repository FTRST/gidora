# Issue votes implementation plan

[Design](../../designs/a12-issue-likes.md)

## Review Focus

Former keys, hidden levels, simultaneous votes and moves, membership loss,
zero and negative comparisons, stale pages, Hebrew and narrow screens.

## Tasks

- [ ] Start with internal/server/votes_test.go, web/mock/server.test.ts and
  web/e2e/votes.spec.ts. Assert 204, duplicate 400, missing 404, private
  names, unchanged watches and dates, search order and accessible actions.
- [ ] Add getVotes, addVote and removeVote in api/operations.json and votes
  in api/overlay.json. Regenerate both clients.
- [ ] Add issue_votes in internal/store/migrations, visible IDs in
  internal/access/security.go, VoteRoutes and voteSummary in
  internal/issues/votes.go. Wire internal/server/server.go and
  internal/issues/{issues,lists}.go. Use auth.ScanUser for the published voter shape.
- [ ] Extend internal/jql/{reference,parse}.go and
  internal/search/{sql,resolve,suggest}.go for votes >= 1 and voter =
  currentUser(). Check sorting and empty sets.
- [ ] Mirror in web/mock/{data,handlers,views,jql,suggestions}.ts.
  Add web/src/issues/Votes.vue beside watching in IssuePage.vue,
  web/src/search/{columns.ts,ColumnValue.vue} and all five locales.
- [ ] Update CHANGELOG.md, docs/known-gaps.md and docs/compat/decisions.md.
  Check formatting, vet, builds, types, UI, translations and the diff.
