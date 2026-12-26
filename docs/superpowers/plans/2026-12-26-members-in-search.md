# Search by group implementation plan

[Design](../../designs/p12-members-in-search.md)

- [x] Add round trips and malformed calls in internal/jql/parse_test.go.
  In internal/server/members_in_search_test.go compare errors across search,
  count, parse and filter saves. Assert counts for all people fields, lost
  access, deactivation and empty groups. Add mock cases in web/mock/server.test.ts.
- [x] In internal/jql/{jql,parse,print}.go store the group name in MembersOf
  and pass membership visibility to NewCatalog. Update internal/filters/filters.go
  and internal/search/{search,parse}.go. Return a FunctionOperand with one name.
- [x] In internal/search/{resolve,sql}.go resolve names together and let params
  return a group_people subquery. Keep custom field existence checks.
  Use inGroup in web/mock/jql.ts.
- [x] Update CHANGELOG.md, docs/known-gaps.md and docs/compat/decisions.md.
  Review the diff, format, vet, type check and build. Leave tests to CI.

## Review Focus

- A missing name under OR, validation=none or validation=warn.
- An escaped quote, a UUID, a second argument or a non-person field.
- A missing assignee with an empty group and a negated comparison.
- Two reviewers, only one in the group, and a watcher who lost access.
