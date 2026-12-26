# Suggestions while typing JQL

[Design](../../designs/f10-jql-suggestions.md)

## Tasks

- [ ] `api/operations.json`: add `getAutoComplete` and `getFieldAutoCompleteForQueryString`,
  then generate the contract and types.
- [ ] `internal/jql/reference.go`: `Catalog.Names() []Name`, `Catalog.Functions() []Function`,
  `Catalog.Find(name) (Field, bool)`, `Catalog.Operators(Field)`, `Catalog.Orderable(Field)`,
  `Reserved` and `Quote`. `parse.go` and `print.go` use the same tables. In
  `reference_test.go`, parse every name with every operator and value, and check that each
  operator, sort and function that isn't listed is refused.
- [ ] `internal/search/suggest.go`: both handlers and one lookup for each kind of value. In
  `internal/server/jql_suggestions_test.go`, check each kind, an outsider, a hidden issue,
  repeated names, email addresses, limits and odd characters. Search for each suggested value.
- [ ] `web/mock/jql.ts` and `handlers.ts`: the same answers, with examples in `server.test.ts`.
- [ ] `web/src/search/scan.ts`: `scan(text, caret): Place | undefined`. In `scan.test.ts`, check
  every place, unfinished quotes, brackets, lists, functions and ORDER BY.
- [ ] `web/src/search/suggestions.ts`: `suggest(place, reference): Option[]` and
  `insert(text, place, option)`. In `suggestions.test.ts`, complete queries and let the
  mock's parser read them.
- [ ] `web/src/search/JqlInput.vue`, used by `SearchPage.vue`, with messages in five
  languages. In `web/e2e/jql-suggestions.spec.ts`, check keyboard, pointer, Escape, failure,
  input methods, Hebrew, width and accessibility. Other specs find the field as a combobox.
- [ ] `docs/compat/decisions.md`, `docs/known-gaps.md`, `docs/ui-ux.md` and `CHANGELOG.md`.

## Review Focus

- A project, label, person, sprint, level or issue that exists only where the viewer can't look.
- Names that are a number, an ID of something else, a reserved word or that contain quotes,
  backslashes, brackets, angle brackets or a line break.
- Custom fields with the name of a built-in field, of each other or of a reserved word.
- The caret inside a word, inside quotes, before other text and in an empty query.
- Late answers after the place in the query changed, and Enter right after typing.
