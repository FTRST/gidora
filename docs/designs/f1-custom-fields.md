# F1 Custom fields in the server

[Issue 78](https://github.com/occupysaas/gidora/issues/78) · [Plan](../superpowers/plans/2026-12-26-custom-fields.md)

## Why

Teams need to keep their own information on an issue. Clients need to discover
what they can send and get a useful error when a value is wrong.

## Decisions

**One definition per server.** A server administrator chooses a type once.
Changing it could invalidate old values. Names may repeat, so use the ID
everywhere. Its number also identifies the one global context. Project lists
and separate contexts would duplicate work before F5.

**Typed rows.** A JSON object on the issue would be simple to fetch, but every
new field would need its own expression index for ordered searches. It would
also need code to keep references valid. Use one row per issue, field and
position with exactly one value. Use foreign keys for choices and people,
numeric for exact decimals, and a text search index for documents. Read values
for the whole page together and resolve people with the existing user lookup.

**Keep old values.** Refuse to delete a choice in use. Disabling it lets old
issues keep it. Trash hides a field even in history. Restore brings it back.
Only permanent deletion removes its values. A history item stores the field name, IDs and
display text at the time of the edit. As for descriptions, omit document text.

**Serialize changes to a definition.** Lock the field for option changes and
take shared locks in ID order when saving values. Keep the existing issue lock
and replace only supplied fields. This lets unrelated issues change together
without a choice disappearing between validation and save.

**Values and limits.** Accept one replacement per field. Keep list order and
reject duplicate entries. A disabled choice or former assignee can stay in
the list. Match a choice by ID first, then by text ignoring case. Limit choice
text to 255 characters, like names. Use the finite range of a browser number
and at most 15 significant digits. PostgreSQL keeps the decimal digits.

**Administration.** Return a completed task for permanent deletion. A background
worker would need another API for progress. History pages filter out removed
fields before counting. This keeps the other items in a save without editing
project data when a server administrator removes a field.

## What changes

- Add three empty tables. Existing issues start with null custom fields.
- Serve the existing field, context and option operations. Limit the server to
  200 fields including trash and each field to 1,000 choices including disabled ones.
- Extend issue writes, reads, history, field lists and form metadata. Reuse
  descriptions' document checks and assignment eligibility. Keep numeric input
  as decimal text through validation and storage.
- Follow the same rules in the mock and supply contract examples.

## Tests

Exercise all eight types, field filters, paging, history, failed saves,
permissions, hidden projects, deletion, restoration and concurrent edits.
Check each mock operation against the contract.

## Left for later

Pages (F2 and F3), JQL (F4), scopes (F5), calculated fields and expansions.
