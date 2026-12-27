# A23: Remaining operations for people, roles and security

Issue: [#232](https://github.com/occupysaas/gidora/issues/232), part of [#41](https://github.com/occupysaas/gidora/issues/41)

- **Track:** A, REST API
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- The operations that finished areas left out: searching and choosing people, preferences, language, role members, permitted projects, and issue security schemes.
- No operation shows more about people or groups than the app does.

## Out of scope

- Operations that only run inside apps.

## Code areas

- `internal/users`, `internal/projects`, `internal/access`

## Operations

From the public API descriptions, by operation ID. If one doesn't fit Gidora, leave it
out and say why in `docs/compat/decisions.md`.

`findUsersAndGroups`, `getSecurityLevels`, `setDefaultLevels`, `searchProjectsUsingSecuritySchemes`, `associateSchemesToProjects`, `searchSecuritySchemes`, `updateIssueSecurityScheme`, `getIssueSecurityLevelMembers`, `addSecurityLevel`, `removeLevel`, `updateSecurityLevel`, `addSecurityLevelMembers`, `removeMemberFromSecurityLevel`, `removePreference`, `getPreference`, `setPreference`, `getLocale`, `getPermittedProjects`, `setActors`, `getProjectRoleDetails`, `deleteProjectRoleActorsFromRole`, `getProjectRoleActorsForRole`, `addProjectRoleActorsToRole`, `removeUser`, `findBulkAssignableUsers`, `bulkGetUsersMigration`, `resetUserColumns`, `getUserDefaultColumns`, `setUserColumns`, `getUserEmail`, `getUserEmailBulk`, `findUsersWithAllPermissions`, `findUsersForPicker`, `findUsersByQuery`, `findUserKeysByQuery`, `getAllUsersDefault`

## Decisions needed

- Which ones would reveal email addresses or groups, and stay out.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a23-people-operations.md`.
3. Work on a branch named `a23-people-operations`. The pull request says `Closes #232`.
