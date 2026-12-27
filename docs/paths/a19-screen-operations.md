# A19: Published operations for screens

Issue: [#228](https://github.com/occupysaas/gidora/issues/228), part of [#41](https://github.com/occupysaas/gidora/issues/41)

- **Track:** A, REST API
- **Size:** Large
- **Needs:** [A5](a5-issue-types.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- The documented operations for screens, their tabs, and which screen counts for creating, editing and viewing.
- Tabs on forms and issues, also by keyboard.
- Today's screens and choices keep working.

## Out of scope

- The older field configurations, which the public description marks as deprecated.

## Code areas

- `internal/fields`
- `web/src/fields`, `web/src/issues`
- migrations

## Operations

From the public API descriptions, by operation ID. If one doesn't fit Gidora, leave it
out and say why in `docs/compat/decisions.md`.

`getScreensForField`, `getIssueTypeScreenSchemes`, `createIssueTypeScreenScheme`, `getIssueTypeScreenSchemeMappings`, `getIssueTypeScreenSchemeProjectAssociations`, `assignIssueTypeScreenSchemeToProject`, `deleteIssueTypeScreenScheme`, `updateIssueTypeScreenScheme`, `appendMappingsForIssueTypeScreenScheme`, `updateDefaultScreenScheme`, `removeMappingsFromIssueTypeScreenScheme`, `getProjectsForIssueTypeScreenScheme`, `getScreens`, `createScreen`, `addFieldToDefaultScreen`, `getBulkScreenTabs`, `deleteScreen`, `updateScreen`, `getAvailableScreenFields`, `getAllScreenTabs`, `addScreenTab`, `deleteScreenTab`, `renameScreenTab`, `getAllScreenTabFields`, `addScreenTabField`, `removeScreenTabField`, `moveScreenTabField`, `moveScreenTab`, `getScreenSchemes`, `createScreenScheme`, `deleteScreenScheme`, `updateScreenScheme`

## Decisions needed

- How three layers of schemes stay understandable in the app.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a19-screen-operations.md`.
3. Work on a branch named `a19-screen-operations`. The pull request says `Closes #228`.
