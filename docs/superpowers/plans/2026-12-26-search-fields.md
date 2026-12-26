# Search by custom fields

[Design](../../designs/f4-search-fields.md)

1. Add internal/server/search_fields_test.go and web/e2e/search-fields.spec.ts.
   Expect exact counts, positioned errors, private results and stable pages.
   Update the obsolete rejection in internal/jql/parse_test.go.
2. In internal/jql/{jql,parse}.go give the parser active definitions and
   return canonical names with typed metadata. Pass fields.List from
   internal/search/{search,parse}.go and internal/filters/filters.go.
   Reuse the list in internal/issues/{issues,custom}.go when writing pages.
3. In internal/search/{resolve,sql,custom}.go batch choices and people,
   build typed predicates and reuse sort keys for the boundary. Add the
   short text GIN index in internal/store/migrations/*_search_fields.sql.
4. Update web/mock/{jql,handlers,server.test}.ts for the same queries. In
   web/src/search/{SearchPage.vue,Results.vue,query.ts,query.test.ts} select five keys
   from the tree and show values with web/src/issues/{CustomField,CustomValue}.vue.
   Check labels, values, width and axe in English, German and Hebrew.
5. Update CHANGELOG.md, docs/known-gaps.md and docs/compat/decisions.md.
   Review changes and run formatting, vet, builds and web static checks.
   Leave tests to CI.

## Review Focus

- Duplicate names after restore, built-in aliases and quotes in sort fields.
- Negative decimals, invalid dates, choices named like IDs and mixed lists.
- Hidden projects under OR and NOT, hidden people and missing cursor rows.
- Repeated fields, a sixth field, long words and right-to-left text.
