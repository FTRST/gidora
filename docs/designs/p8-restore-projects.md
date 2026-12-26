# P8 Restore projects from the trash

[Plan](../superpowers/plans/2026-12-26-restore-projects.md)

## Why

A deleted project goes to a trash that only the database showed. A wrong click
could not be undone, and nothing could be deleted from the trash either.

## Decisions

**Nothing leaves the trash by itself.** A deadline could destroy work that nobody
looked at. The page says when each project was deleted and by whom. Projects from
before this release have no name.

**Server administrators only, in every step.** `visible_projects` doesn't change, so
a project in the trash stays invisible everywhere else, also to them. Others get an
empty list, 404 when they delete, and 403 when they restore, whether or not the
project exists.

**Published operations where they exist:** `restore`, `status=deleted` in the project
search, and `enableUndo=false` to delete for good. `restore` has no body, so Gidora's
`restoreProject` takes another key and answers with what changed. From the trash,
deleting for good takes only the ID, because several projects can have had one key.

**A taken key needs a new one.** Restoring gives 400 at `projectKey` if another project
has the key or had it before. Issues keep their numbers. The former keys, and the old
one if it is free, lead to the project again. The answer lists those that others have.
It takes the same lock as creating and renaming.

**What the trash uses can't be deleted.** The alternative was to repair the project
when it comes back. But a foreign key would by then have replaced a role or permission
scheme with the default, which may allow more, or removed a security level, which
opens the issue. Nobody could tell afterwards. So these deletions now give 409 with
the keys in `errors.trash`, and the pages name the projects:

| Changed while in the trash | What happens |
| --- | --- |
| Workflow, status, or choice of a field deleted | A foreign key blocked it already. The answer now names the projects. |
| Role, permission scheme, security scheme or level deleted | Blocked now, with the names. |
| Workflow without an issue's status | Repaired: the issue gets the initial status. |
| Status no longer in the category To Do | Repaired: issues leave the backlog, as they do in live projects. |
| Group deleted | Its access goes. That is never more. |
| Custom field or screen deleted | Values go with a field everywhere. The default screen takes over. |
| Lead inactive | Allowed for live projects too. Accounts are never deleted. |
| Sprints and board columns | Only the project changes them. Columns skip statuses that the workflow lacks. |

**The initial status replaces a missing one**, with a history entry by the
administrator. Asking for a replacement, as switching a workflow does, would need
another preview for a rare case.

**An unfinished import can't be restored.** Its record in `jira_imports` hides the
project from members, and the trash removes that record. A mark on the project
remembers it. Restoring gives 409, and only deleting for good is left. For projects
that are in the trash already, the migration takes a lead who isn't a member as the
sign, because only the end of an import adds them. A finished import can be restored,
but importing again then creates a second project.

**Deleting for good asks for the key** and says that issues, comments and files go too.

**A page of its own**, "Deleted projects", with a link on the projects page. It is at
`/deleted-projects`, because `/projects/deleted` could be a project's key.

## What changes

- Migration: `deleted_by`, `trashed_keys` and `import_unfinished` on projects.
- `internal/projects`: search, trash and delete for good.
- `internal/trash`: restoring in one transaction. It is a package of its own because
  `workflows` imports `projects` through `issues`.
- `internal/workflows/restore.go`: the repair, with the code that remaps issues.
- `internal/access/trash.go`: `InTrash`, called before each deletion above.
- Web: the page, and one notice on the pages for roles, schemes, security, workflows
  and choices.

## Tests

`internal/server/trash_test.go`, `TestTrashMigration`, the mock server's tests and
`web/e2e/deleted-projects.spec.ts`.

## Left for later

- Deleting a project in the web app. There is no button yet, so no confirmation could
  say that an administrator can restore it.
- Choosing the replacement for a missing status.
- Finding projects whose role, scheme or level was deleted before this release.
- A trash for issues.
