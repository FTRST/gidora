# Restore projects implementation plan

Goal: server administrators see deleted projects, restore them or delete them for good.
See [P8](../../designs/p8-restore-projects.md).

- [x] internal/store/migrations: new columns, the import mark and its upgrade.
  `TestTrashMigration` in store_test.go marks only the project without its lead.
- [x] api/operations.json and overlay.json: `restore` and `restoreProject`.
- [x] internal/server/trash_test.go: the list, restoring and deleting for good, each as
  administrator, member and outsider. Keys that are taken, former or shared by two
  deleted projects. Restoring while others take the key.
- [x] internal/projects/projects.go: `search`, `remove`, `purge`, exported `Get`.
- [x] internal/trash/trash.go: `restore(ctx, user, idOrKey, newKey) (RestoredProject, error)`.
- [x] internal/workflows/restore.go: `Repair(ctx, tx, user, project)`. Tests check the
  status, history, backlog and counts.
- [x] internal/access/trash.go: `InTrash(ctx, tx, using, args...)` in the deletions of
  workflows, statuses, roles, schemes, levels and choices. Tests check `errors.trash`,
  and that a level still hides its issue afterwards.
- [x] web/mock/trash.ts with a test in server.test.ts.
- [x] web/src/projects: DeletedProjectsPage.vue, TrashNotice.vue and trash.ts. Messages
  in five languages. web/e2e/deleted-projects.spec.ts.
- [x] Changelog, decisions and known gaps.

## Review Focus

1. An answer that tells someone other than a server administrator about the trash.
2. Restoring that gives anyone more access than before.
3. Lock order: workflow changes, role deletion, administrator, project, schemes, keys.
4. A scheme, role or level deleted while its project is being trashed or restored.
5. Two people who restore, delete for good or take the key at the same moment.
6. The upgrade: which projects already in the trash get the import mark.
