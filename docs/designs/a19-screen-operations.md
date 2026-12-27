# A19 Screen operations

## Why

Clients need to arrange tabs and choose different forms without changing how old projects work.

## Decisions

Keep the ordered fields and their Gidora visibility and required flags. Splitting each old screen into three would break references from moves and make later edits diverge. Add ordered tabs with stable IDs. An unmarked field belongs to the first tab. Pin project, type and summary outside tabs on ordinary forms. Moves still use Edit entries and never ask for these three.

Use a screen scheme for the default and optional operation choices, and a type scheme mapping types and a fallback to screen schemes. Migrate each project's choices together. Simple assignments copy shared mappings for just that project. This avoids silently changing other projects. Show effective choices and other projects before editing. Keep the project lock before screen_revision and type locks after it. Published writes serialize there without a version check. App writes still check the catalogue version.

## What changes

Resolve the operation in the existing field query. Use metadata configuration for tab names and issue properties for page order. Keep hidden forms mounted. Use arrow keys in reading order and reveal errors before focusing them. Deleting a tab moves fields to the first survivor.

## Tests

Check upgrade, privacy, writes, fallback, references, keyboard navigation and narrow layouts.

## Left for later

Deprecated field configurations.
