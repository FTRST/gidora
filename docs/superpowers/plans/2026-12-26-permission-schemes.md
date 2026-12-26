# Permission schemes implementation plan

Goal: a scheme says who has each permission in the projects that use it.
See [P6](../../designs/p6-permission-schemes.md).

- [ ] Migration: `permission_schemes`, `permission_grants`, `projects.permission_scheme_id`,
  the views `project_permissions` and `issue_permissions`, and the functions about who sees
  what. Test in internal/server/schemes_test.go: an old database allows exactly the same.
- [ ] api/operations.json and api/overlay.json: 11 documented operations, `getProjectAccess`,
  and role details without permissions.
- [ ] internal/access: `Lock`, `Require`, `Grants.OnIssue`, with the scheme locked before
  groups and roles.
- [ ] internal/issues, comments, server/permissions.go, users, projects: read the views.
  Assert that `mypermissions`, `permissions/check` and the action itself agree.
- [ ] internal/schemes: `Routes(mux, accounts, projects)`. Assert 400 for each refused
  holder, 409 for a stale version and a used scheme, 404 for a scheme of someone else.
- [ ] Web: permissions/SchemesPage.vue, SchemePage.vue, SchemeGrants.vue,
  ProjectPermissions.vue, AccessReasons.vue, five languages, e2e/schemes.spec.ts.
- [ ] Mock server with the same rules, changelog, decisions, known gaps.

## Review Focus

1. A query that still takes a role for the right to see a project.
2. A reporter or assignee grant that counts without its issue, or after the change.
3. A permission that is taken away while a change waits for a lock.
4. A stale save that brings back a removed grant.
5. A scheme, person or group that a project administrator shouldn't learn about.
6. `TRUNCATE users CASCADE` in the demo, which must not empty the schemes.
