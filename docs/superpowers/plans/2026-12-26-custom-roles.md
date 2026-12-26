# Custom roles implementation plan

[Design](../../designs/p4-custom-roles.md)

- [x] In internal/server/custom_roles_test.go and web/e2e/roles.spec.ts cover
  403 for non-admins, 404 for hidden projects, 409 for stale grants or a role
  in use, swap, assignment, editing and accessible dialogs.
- [x] Add custom_roles.sql under internal/store/migrations with the next free
  prefix. In internal/access/access.go lock roles and read keys. Use them in
  internal/server/permissions.go, internal/projects/projects.go,
  internal/users/users.go and internal/issues/fields.go.
- [x] In internal/projects/roles.go and role_admin.go implement the contract
  and GET/PUT /rest/gidora/1/role/{id}/permissions with version and permissions.
  Register in internal/server/server.go. Choose a suitable role in internal/demo/demo.go.
  Clarify the reset flag in cmd/gidora/main.go and README.md.
- [x] Describe the extension in api/overlay.json. Update web/mock/data.ts,
  roles.ts, permissions.ts, views.ts, handlers.ts, contract.ts and server.test.ts.
  Include the overlay in Dockerfile and .dockerignore for the Vite build.
- [x] Add web/src/people/RolesPage.vue, ui/CheckBox.vue and the route in
  router.ts. Link from people/PeoplePage.vue. Update projects/ProjectMembers.vue,
  projects/members.ts, projects/ProjectPage.vue, issues/choices.ts, issues/names.ts,
  issues/IssueDialog.vue, api/client.ts, api/roles.ts and locales/{en,de,fr,pt-BR,he}.json.
- [x] In internal/comments/comments.go and internal/issues/issues.go check
  DELETE_ALL_COMMENTS independently. Adapt internal/auth/people.go and
  internal/users/groups.go to the grant list. Test moving members from a
  deleted role and preserving roles on reset in internal/server/custom_roles_test.go.
- [x] Update CHANGELOG.md, docs/known-gaps.md and docs/compat/decisions.md.
  Review the diff and run formatting, vet, type, UI, locale and build checks.

## Review Focus

- A renamed lead role, a reused name and names differing only in case.
- Simultaneous revocation and assignment, default change and deletion.
- Omitted role on an existing membership, hidden and trashed projects.
- Duplicate grants, global keys, missing versions and a swap to the same ID.
- Long mixed-direction names, narrow dialogs and stale edits.
