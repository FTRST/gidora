# Custom fields implementation plan

[Design](../../designs/f1-custom-fields.md)

## Tasks

- [x] In internal/server/custom_fields_test.go use newIssueSite to check 403,
  404, field errors, metadata, filtered reads, grouped history and racing writes.
  Add all F1 examples and a round trip in web/mock/server.test.ts.
- [x] Add internal/store/migrations/*_custom_fields.sql. In internal/fields/fields.go
  provide List, Schema and Routes. Add option batches in internal/fields/options.go.
  Register in internal/server/server.go. Check limits inside the lock.
- [x] In internal/issues/custom.go validate and save values in the issue transaction
  and load by issue IDs. Connect internal/issues/{issues,fields,history,lists}.go
  to the same definitions. Assert exact decimals and unchanged field siblings.
- [x] Extend web/mock/{contract,data,fields,handlers,views}.ts with typed operations,
  stored values and filtered views. Check permanent deletion returns a completed task.
- [x] Update CHANGELOG.md, docs/known-gaps.md and docs/compat/decisions.md.
  Run formatting, vet, builds, type, UI and locale checks. Leave tests to CI.

## Review Focus

- Repeated names, Unicode limits and duplicate options differing in case.
- Empty arrays, wrong contexts, disabled choices and former members.
- Exponents, a sixteenth significant digit and invalid leap days.
- Concurrent deletion, hidden issues, mixed history and excluded fields.
