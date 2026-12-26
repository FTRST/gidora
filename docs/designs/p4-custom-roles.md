# P4 Roles that administrators define

[Issue 73](https://github.com/occupysaas/gidora/issues/73) · [Plan](../superpowers/plans/2026-12-26-custom-roles.md)

## Why

A team may want someone to comment without editing issues. A fixed list of
roles cannot express that. The permission checks from P3 already name each action.

## Decisions

Share roles across projects. Keep one role per membership so replacing a role
still removes its old grants. Queries combine grants by union for future groups.
Keep the P3 grants and IDs. MODIFY_REPORTER stays reserved for server admins,
as in P3. The other project grants can be assigned. Everyone can browse their
projects. The lead keeps role 1 and that role keeps all assignable grants.
Names can change, including that one. Translate only unchanged built-in names.

Use a single setting referencing the default role instead of independent flags
that could leave no default. It starts at 2. The demo picks a role with enough
grants even if the default can only read. Roles have no foreign key to users.

Keep the standard role responses. The Gidora permissions resource returns the
version, grants, membership count and role details together. Its PUT can save
name and description with the grants in one transaction. Creation starts with
browse alone. The editor can retry the second step without creating a duplicate.
Setting the default is an explicit action. Keep the extra operations in the
overlay with local types until contract regeneration is allowed.

### Concurrent changes

A writer locks the project, then the caller's roles FOR SHARE. Assignment also
locks the target's roles. Read grants in a new statement after waiting. A grant
or name change locks just its role FOR UPDATE and never needs a project.
Member changes take the project first and share the destination role lock.
Shared locks are compatible. Default changes lock the chosen role before
updating the single setting and never wait for a project.

Membership changes take a shared advisory lock before the project lock.
Deletion takes the exclusive lock first, then locks affected visible projects
in ID order and finally the roles in ID order. Without the advisory lock a
new membership could appear after we listed the projects. Creating a project
or changing a lead can only add the protected role, so neither needs it.
Other writers lock one project. No writer holding a role needs another project.
Build the actor response before releasing the project lock so a swap cannot
change the result of a successful addition. Move live memberships before
deleting. In the trash, hidden memberships follow the foreign key default.
Deletion briefly blocks membership changes across projects. Other writes in
unrelated projects can continue.

## What changes

Migrate membership by name once. Search, assignment, permission reports and
writes read the same grants. Server administrators reach Roles from People.
The editor groups permissions by project, issue and comment. Deletion shows
the count and asks for a replacement. Project settings list the current roles.

## Tests

Exercise custom grants through HTTP, including hidden projects, invalid keys,
stale saves, role swaps, lead protection and assignment. Check the editor,
discard warning, width and accessibility in the browser.

## Left for later

Group grants (P5), different grants per project (P6) and restoring trash.
