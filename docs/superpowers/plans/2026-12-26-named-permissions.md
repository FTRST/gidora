# Named permissions implementation plan

Follow [P3](../../designs/p3-named-permissions.md). Keep access unchanged.

## Tasks

- [x] In internal/server/permissions_test.go compare every grant with real
  requests for six actors. Assert 404, 403 and field errors separately.
  In web/e2e/permissions.spec.ts check individual controls, retry and axe.
- [x] In internal/access/access.go add Permission, Require and the table.
  Update the assignable_users function in internal/store/migrations/.
  In internal/projects/{projects,roles}.go, internal/issues/{issues,fields,rank}.go,
  internal/comments/comments.go, internal/users/{users,groups}.go and
  internal/auth/people.go ask for named permissions. Check assignment and
  project search against the same grants.
- [x] Register internal/server/permissions.go in internal/server/server.go.
  Return api.Permissions for GET mypermissions and permissions, and
  api.BulkPermissionGrants for POST permissions/check. Check former keys,
  duplicate IDs, unknown permissions and requests for another account.
- [x] Add usePermissions in web/src/projects/permissions.ts. Remove role
  inference from web/src/projects/members.ts. Use can(key) in projects/{ProjectPage,ProjectsPage}.vue,
  boards/BoardPage.vue and issues/{IssuePage,IssueActivity,IssueComments,IssueDialog}.vue.
  Update web/mock/{handlers,permissions,server.test}.ts and the member fixture in web/e2e/projects.spec.ts.
- [x] Update CHANGELOG.md, docs/compat/decisions.md and docs/known-gaps.md.
  Format, vet, type check, check UI and locales, build both and review the diff.
  Leave test execution to CI.

## Review Focus

- An administrator without membership, or with Viewer membership.
- A demoted comment author and a non-author with project administration.
- A membership change while a writer waits for the project lock.
- Assignee and reporter in different parts of a single edit.
- Hidden IDs in a mixed batch, and repeated or conflicting contexts.
- A slow response arriving after a page change.
