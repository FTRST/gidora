# A20: Which fields each project has

Issue: [#229](https://github.com/occupysaas/gidora/issues/229), part of [#41](https://github.com/occupysaas/gidora/issues/41)

- **Track:** A, REST API
- **Size:** Medium
- **Needs:** [A19](a19-screen-operations.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- The documented field schemes: which fields a group of projects has, and which are required.
- They fit the field settings of F8. A field is never both there and not there.

## Out of scope

- Different names for a field in each project.

## Code areas

- `internal/fields`
- `web/src/fields`

## Operations

From the public API descriptions, by operation ID. If one doesn't fit Gidora, leave it
out and say why in `docs/compat/decisions.md`.

`getFieldAssociationSchemes`, `createFieldAssociationScheme`, `removeFieldsAssociatedWithSchemes`, `updateFieldsAssociatedWithSchemes`, `removeFieldAssociationSchemeItemParameters`, `updateFieldAssociationSchemeItemParameters`, `getProjectsWithFieldSchemes`, `associateProjectsToFieldAssociationSchemes`, `deleteFieldAssociationScheme`, `getFieldAssociationSchemeById`, `updateFieldAssociationScheme`, `cloneFieldAssociationScheme`, `searchFieldAssociationSchemeFields`, `getFieldAssociationSchemeItemParameters`, `searchFieldAssociationSchemeProjects`, `removeAssociations`, `createAssociations`, `getFieldProjectAssociations`, `replaceCustomFieldOption`, `getProjectFields`

## Decisions needed

- Which of the two decides when they disagree.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a20-field-schemes.md`.
3. Work on a branch named `a20-field-schemes`. The pull request says `Closes #229`.
