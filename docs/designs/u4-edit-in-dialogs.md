# U4: Create and edit in dialogs everywhere

Issue [#293](https://github.com/occupysaas/gidora/issues/293) · [Plan](../superpowers/plans/2026-12-27-edit-in-dialogs.md)

## Why

Some pages were forms, others showed values with a button, and projects had
fields to edit in place. Now a page shows what is set, and a button opens a
dialog to change it, with Cancel and Save at the bottom.

## Decisions

**What a dialog edits.** One button for what is saved together, not one per
field. So a project's name, key, lead and description share a dialog, which sends
only what changed.

**Large with tabs** for board columns, sign-in settings and issue security schemes.
They have two kinds of settings each. Everything else fits a normal dialog.

**Pages show the values in words**, such as "Turned on". A checkbox that can't be
changed there would look like one that can.

**Errors stay in the dialog**, with what was typed. "Settings saved." is on the
page after the dialog has closed. The page loads again without a spinner, so the
button that opened the dialog gets the focus back. If the button is gone, the
focus goes to what was added, or to the title.

**No address.** Links to the pages still work and show the values. A link that
opens a dialog would also need an answer for people who may not edit.

**New issue security schemes** start with only a name, as other schemes do. The
page of the new scheme opens, where levels are added. Saving stays on that page.

**A board that someone else changed.** The dialog says so and offers to reload
inside it. "One column per status" acts at once, so it's beside Cancel and Save.

## What changes

| Page | Before | Now |
|---|---|---|
| Account: notifications | Form | Values, Edit settings |
| Account: when emails arrive, quiet hours | Form | Values, Edit settings |
| Account: password | Form | Change password |
| Board columns | Form | List of columns, Edit columns (large, two tabs) |
| Estimates | Form | Current field, Edit settings. A new field opens the dialog with the field chosen |
| Issue type schemes: add a type | Form in each scheme | Add to scheme |
| Priority schemes: add a priority, add a project | Two forms in each scheme | Add to scheme, Add project |
| People: email | Checkbox and Save | Value, Edit settings |
| People: a group | Form to add someone | Add to group |
| People: server settings | Form | Values, Edit settings |
| People: sign-in settings | Form | Values, Edit settings (large, two tabs) |
| People: issue security | Form for a new scheme in the list | Add scheme |
| People: an issue security scheme | Form | Levels and members, Edit scheme (large, two tabs, with a dialog for members) |
| Project: issue security | Form | Current scheme, Change issue security scheme |
| Project: name, key, lead, description | Each edited in place | Edit project |
| Limits for files | Each edited in place | Change limit |

## What stays

| Where | Why |
|---|---|
| Fields, comments and files on an issue | People read and write there at the same time. The roadmap item leaves them out |
| Sign-in, and the page behind a password link | Nothing is behind the form |
| Filters and choices of what to see: search, administration log, lists, boards, reports | They change the view and save nothing |
| Workflow editor | It needs the whole page for its diagram and list, and keeps drafts to come back to |
| Import from Jira | Steps of a longer process, with a report at the end |
| Why someone has access, trying a rule | They answer a question and change nothing |
| Automatic watching, alerts in this browser | One button that acts at once |
| Move, Make default and Remove in lists | One press, and nothing to type |
| Copying a new token or secret | Only shows a value |
| `/components` | Shows how forms look |

## Checked

`npm run check:ui` refuses a `<form>`, a Save or Create button, or `InlineEdit`
outside `AppDialog`. `InlineEdit` is fine in `web/src/issues`. The script lists the
files that may have a form in the page, with the reason, and refuses an entry
that isn't needed any more. It reads one file at a time, so a form in a component
of its own needs an entry even if a dialog holds it. It doesn't see a form made of
fields and a button with another name.

## Tests

`web/e2e/edit-in-dialogs.spec.ts` covers cancelling, a failed save and the focus.
The tests of each page use its dialog, also at 320 pixels, in the dark theme and in
Hebrew.
