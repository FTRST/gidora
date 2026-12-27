# A5: Issue types that administrators define

Issue: [#214](https://github.com/occupysaas/gidora/issues/214), part of [#41](https://github.com/occupysaas/gidora/issues/41)

- **Track:** A, REST API
- **Size:** Large
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Create, rename and delete issue types, with an icon from a fixed set.
- Choose which types a project offers, with the documented schemes.
- Code that knows the built-in types works with any type.

## Out of scope

- Epics and sub-tasks (A6).
- A workflow for each type (A18).

## Code areas

- `internal/metadata`, `internal/projects`
- `web/src/fields`
- migrations

## Operations

From the public API descriptions, by operation ID. If one doesn't fit Gidora, leave it
out and say why in `docs/compat/decisions.md`.

`createIssueType`, `getIssueTypesForProject`, `deleteIssueType`, `getIssueType`, `updateIssueType`, `getAlternativeIssueTypes`, `getIssueTypePropertyKeys`, `deleteIssueTypeProperty`, `getIssueTypeProperty`, `setIssueTypeProperty`, `getAllIssueTypeSchemes`, `createIssueTypeScheme`, `getIssueTypeSchemesMapping`, `getIssueTypeSchemeForProjects`, `assignIssueTypeSchemeToProject`, `deleteIssueTypeScheme`, `updateIssueTypeScheme`, `addIssueTypesToIssueTypeScheme`, `reorderIssueTypesInIssueTypeScheme`, `removeIssueTypeFromIssueTypeScheme`

A15 builds the four operations for issue type properties, with those of other entities.

## Decisions needed

- What happens to issues whose type is deleted or no longer offered.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a5-issue-types.md`.
3. Work on a branch named `a5-issue-types`. The pull request says `Closes #214`.
