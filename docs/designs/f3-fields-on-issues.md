# F3 Custom fields on issues

[Issue 80](https://github.com/occupysaas/gidora/issues/80) · [Plan](../superpowers/plans/2026-12-26-fields-on-issues.md)

## Why

People need to see and change what their team tracks without scrolling past
dozens of unused fields to get to the activity.

## Decisions

**Group by space needed.** Keep edit metadata order within each column.
Put documents below the description so the editor has room. Put the rest
below the details. One button reveals empty fields in both columns. Readers
only see values. Start More fields closed in the dialog and open it on errors.

**Share the metadata.** Reuse edit metadata for the page and Edit all. Read
every page of create metadata for the suggested type since F1 fields apply
to all types. Keep built-in controls usable during loading and after failure.
Use field IDs since two fields can have the same name.

**Use the eight F1 types.** The server has single and multiple people, and
calendar dates only. A date and time would need another server type. Add
one choice or person at a time and list selections in order with a remove
button each. A native multiple select needs modifier keys and loses order.
Keep unavailable selections visible until removed. Reset people when
switching projects so a name from another project cannot be submitted.

**Numbers stay text until submission.** Accept a decimal point or the page's
decimal separator, without grouping. Check significant digits before conversion.
Use the original JSON decimal for very small values that lose precision in a
browser number. Display up to 15 significant digits in the page language.

## What changes

Use the existing inline editor, form controls, document renderer and permission
check. Keep drafts separate from refreshed values. Send only changed IDs and
clear with null. Isolate the saved name in history like the before and after text.
No demo fields or new endpoints.

## Tests

Exercise creation, editing, clearing, validation, permissions, historical names,
unavailable choices, metadata failure and 30 fields at 320 pixels in three languages.

## Left for later

Field administration (F2), search (F4), field scopes (F5) and a date and time type.
