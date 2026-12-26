# A1: Fields, priorities and statuses API

Issue: [#19](https://github.com/occupysaas/gidora/issues/19)

## Decisions

**The lists come from code.** Types, statuses, priorities and the resolution are
the same in every project, as C4 decided, so these operations read
`internal/metadata` and need no database. Anyone who is signed in can read them.

**The fields are the ones that issues have.** `getFields` uses the same list as
the forms, plus the fields that nobody sets directly: project, status,
resolution, created and updated. A test compares it with a real issue, so a new
field can't be forgotten.

**The statuses of a project** follow the project's visibility. A former key works.

**Labels** come only from issues the viewer can see. A label like "merger" would
otherwise reveal a private project.

**Fields without a meaning in Gidora are left out** of the answers, not sent
empty. All of them are optional. They are listed in
[docs/compat/decisions.md](../compat/decisions.md).

Metadata for creating and editing issues was already built with C4.

## Left for later

- Q2: `searchable`, `orderable` and `clauseNames` in `getFields`, once issues can
  be searched and sorted.
- A new field, for example comments or attachments, has to be added to
  `readOnlyFields` in `internal/issues` or to the form fields.
