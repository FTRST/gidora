# A23 People, roles and security

[Issue 232](https://github.com/occupysaas/gidora/issues/232) · [Plan](../superpowers/plans/2026-12-27-people-operations.md)

## Why

Clients need the same choices and limits as people using the app.

## Decisions

| Operation | Who may | What it shows | What it hides |
|---|---|---|---|
| findUsersForPicker, findUsersAndGroups, getAllUsersDefault | Signed in | Active directory entries and public group names in the combined picker | Group membership and other people's addresses except for server admins |
| findBulkAssignableUsers | Project readers | Eligible people in any named live project | Outsiders, inactive people and hidden projects |
| findUsersByQuery | Project readers | Visible active reporters or assignees on listed issues | Hidden and archived work |
| findUsersWithAllPermissions | Project administrators | Visible active people with every grant and access to the context | Other projects and private issues |
| getPermittedProjects | Signed in | Own projects granting every key | Hidden projects and denied grants |
| getLocale, getPreference, setPreference, removePreference | Account owner | Mail language, time zone and automatic watching | All other settings |
| getProjectRoleDetails, setActors | Project administrators | Role details filtered by direct or group membership, direct actors on replacement | Other projects and group rosters |
| getSecurityLevels, searchSecuritySchemes, searchProjectsUsingSecuritySchemes, getIssueSecurityLevelMembers | Server administrators | Levels, holders and visible project IDs | Trashed projects |
| updateIssueSecurityScheme, setDefaultLevels, addSecurityLevel, updateSecurityLevel, removeLevel, addSecurityLevelMembers, removeMemberFromSecurityLevel, associateSchemesToProjects | Server administrators | Completion or conflict | No names of affected projects |

Search names only. Filter before paging so a hidden account cannot move a page boundary.
Use the last language saved for mail, falling back to English. A browser may have its own choice.
Share the email schedule’s time zone and recheck held mail when it changes. Accept only
`jira.user.locale`, `jira.user.timezone` and `autoWatch`. Free text could hold secrets.

Take the role deletion guard, project and schemes, then named groups and roles.
Replace both kinds of actor in one statement because a caller can lose access. Keep the lead and refuse
unknown categories. Default actors would silently grant access to future projects, so
leave those operations out.

Use the existing audited scheme writer. Lock schemes in ID order before holders,
and the project first on association. Lock affected issues in ID order before remapping. Use the current version under lock for partial
changes and bump it so stale app saves fail. Require an explicit destination for
each used level. Keep unlevelled issues unchanged. Finish in one transaction like
workflow switches because bulk issue jobs have no scheme task.

## What changes

Extend the contract, server and mock. Reuse stored choices, role assignments,
level checks and issue history. No page or migration.

## Tests

Exercise each row with an administrator, a member and an outsider. Check rollback
on bad actors, defaults and mappings, and verify versions and hidden results.

## Left for later

No account deletion, app email access, legacy user keys, arbitrary properties,
default actors or personal server columns. Search uses browser, filter and site columns.
