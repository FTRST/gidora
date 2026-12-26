# F5 Screens

[Issue 82](https://github.com/occupysaas/gidora/issues/82) · [Plan](../superpowers/plans/2026-12-26-screens.md)

## Why

Teams need different forms for different work. A requirement must hold for
an import as well as for the browser.

## Decisions

Use a named list with create, edit, page and required flags. Separate tabs,
schemes and configurations would give administrators several places to check.
Keep project, type and summary first. Project stays fixed on edit. Status
still belongs to the workflow. Prefer a type override to the project choice,
then fall back to the default.

Use one revision for the catalogue and assignments. This can reject unrelated
administrator edits, but also protects an absent override. Issue writes share
the revision lock. Changes to screens and field availability take it exclusively.
Store the ordered list together. Keep trashed entries in their slots when
saving and filter them on read. New fields join only the default.

Check edits against the type at the start of the edit, matching the form
the person used. Refresh after a type change. Keep values even if hidden.
Require only fields on the current form, and on edit only when supplied.
A missing choice stays missing until an administrator adds one. Existing
disabled choices can stay. Reporter defaults to the caller for people
without permission to choose. Dedicated assignment and transitions keep
their own rules.

## What changes

Add administrator operations for the catalogue and changes. Send page order
and visibility in issue properties so a read-only field can appear without
being editable. Order create and edit metadata before paging or encoding.
Keep the parts of the issue page (long texts, assignee and priority, other
details) and follow the screen's order in each. One long column would push the
comments far down. Link screen settings from Account.

## Tests

Check privacy, stale writes, precedence, trash, field errors, type changes,
page visibility, keyboard reordering, translations and narrow layouts.

## Left for later

Transition screens (F6), tabs, schemes and field configuration operations.
