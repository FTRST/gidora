# F2 Manage custom fields

[Issue 79](https://github.com/occupysaas/gidora/issues/79) · [Plan](../superpowers/plans/2026-12-26-manage-fields.md)

## Why

Server administrators need to manage fields without an API client and see
what they would lose before removing a field.

## Decisions

**One name.** The API has one name per field. Show it as written in every
language and show its ID too, since names may repeat. Translate the eight types.

**Two lists.** F1 search only returns active fields. Add the documented
search for trashed fields so a different administrator can restore a field after a
reload. Local storage would miss changes made elsewhere. Read all pages
within F1's limits so moving a choice across a page boundary works.

**A page for choices.** Up to 1,000 choices need more room than a dialog.
Use buttons to move by one place, so touch and keyboard users can do the
same thing. Keep disabled choices in order and offer to disable a choice
when deletion fails because it is in use.

**Count on confirmation.** Fetch the count when the dialog opens, including
for trashed fields. A list of counts would cost more and go stale sooner.
Count distinct issues through visible_projects. Server administrators see
every live project, but deleted projects are hidden. Say which projects the
count covers. It is a snapshot, since saving an issue can race with trash.
Require the exact name for permanent deletion and wait for a successful
count before either removal.

## What changes

Link /fields beside People and serve choices at /fields/:id. Send
other people to the home page, like the other administrator pages. Reuse F1 writes and add one Gidora
GET at /rest/gidora/1/field/{fieldId}/usage returning a count. 
## Tests

Check access, multi-value counts, deleted projects, trash and missing IDs.
Exercise both pages, confirmations, conflicts, order, width and accessibility.

## Left for later

Issue forms and display (F3), searches (F4) and project scopes (F5).
