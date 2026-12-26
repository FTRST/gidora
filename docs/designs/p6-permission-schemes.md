# P6 Permission schemes

Issue [#76](https://github.com/occupysaas/gidora/issues/76) · [Plan](../superpowers/plans/2026-12-26-permission-schemes.md)

## Why

A role allows the same in every project. Some projects need other rules, or want to
give a group, one person or the reporter a permission without inventing a role.

## Decisions

**A scheme has a name, a description and grants.** A grant is one permission for one
holder: a project role, a group, a person, the project lead, the reporter or the
current assignee. Several projects can share a scheme. Grants add up, and none can
take a permission away. Other documented kinds of holder and unknown permissions get
400, because a dropped grant would mislead.

**One source of truth.** The migration turns the permissions of the roles into the
scheme Default and gives it to every project, so nobody gains or loses anything.
`role_permissions` goes away. Roles keep their name, description and default flag. A
new role allows nothing until a scheme grants it something, and the Roles page says so.

**One view, `project_permissions`,** says who has which permission in a project and
why. Everything reads it: the checks for changes, `mypermissions`, the explanation
for administrators, and the SQL functions about who sees what.

**Seeing a project means having BROWSE_PROJECTS in it**, or being a server
administrator. A role without that permission doesn't show the project. A grant to a
group or person does, without a role. No other permission counts for someone who
can't see the project, so nobody can be assigned an issue that they can't open.

**Reporter and assignee** only work for permissions about an existing issue: editing,
moving, assigning and deleting it, its comments, and managing its watchers. They get
400 for everything else. Hiding single issues is [P7](../paths/p7-issue-security.md).
A change is checked against the issue as it was before, with the issue locked.
`mypermissions` for an issue and `permissions/check` count them. Without an issue they
don't, because nobody could say which issue is meant.

**The Administrator role has every assignable permission in every scheme.** Lists
without these grants get them added, and deleting one gives 400. The lead always has
this role, so no project can be locked out.

**The default scheme is the one from the migration.** New projects start with it. It
can be changed but not deleted, and neither can a scheme that a project uses. Projects
in the trash fall back to it, like memberships do for roles.

**Deleting a holder deletes its grants.** That is what happens to the roles of a
deleted group already, and the swap group doesn't get them either. A replacement role
gets the people of a deleted role but not its grants, since that could allow its other
members more. Both dialogs say how many schemes are affected. People can only be
deactivated, which ends their access and keeps their grants.

**Only administrators can read schemes.** Server administrators see all. Someone who
administers a project sees the scheme of that project, and any other is not found.
The documentation lets everyone read them, but the grants name people and groups, and
projects here are private. The account ID of someone they can't see is shown
without a name.

**Optimistic saving.** Schemes carry a `version`, and a `PUT` that sends an old one
gets 409. A client that only knows the documented fields leaves it out and
overwrites. Unchanged grants keep their IDs.

**Why someone has a permission** is one operation of Gidora's own, for people who
administer the project. It answers about a person that they can see anyway, and names
the roles and groups that matter in this project, never who else is in them.

### Locks

A change in a project locks the project, the **scheme**, the person's groups, the
person's roles, and then the workflow and issue. Permissions are read after that.

The scheme comes before groups and roles, not last. It says which groups count, so
locking groups first could miss one that was granted a moment ago. Saving a scheme also
locks the scheme and then the groups and roles it names, in the order of their IDs.

- Saving waits for changes that are under way, and later ones see the new grants.
- Deleting a group or role locks it and then removes its grants, without asking for the
  scheme. Saving locks what it names before it touches a grant, so one waits for the
  other and neither holds what the other needs.
- A sign-in takes the person and then groups by ID. As in [L5](l5-openid-groups.md), a
  change that locks the groups of two people can still meet it in another order.
  PostgreSQL ends one of the two, and a sign-in starts again.
- Choosing a project's scheme locks the project and then the scheme.

### Speed

Boards and searches call `visible_projects` once per query, with an index for every way
to get a permission. `watcher_ids` runs for each issue, so it asks about one project
and person instead of listing all their projects.

Measured with 2,000 people and 2,000 projects: `visible_projects` for one person took
about 1.3 ms before and 0.4 to 1.9 ms after, `visible_users` 11 ms before and 18 ms after.

## What changes

Migration, `internal/access`, a package `internal/schemes`, the permission operations, and
every query that read roles to find permissions. In the web app: Permission schemes in
People, and Permissions in the project settings. The check boxes leave the Roles page, and
Gidora's own operation for roles has no permissions any more.

## Tests

The upgrade, every kind of holder, seeing without a role and a role without seeing,
reporter and assignee before and after a change, everything that is refused, private
schemes, stale saves, deletion, a save during a change, and agreement between
what is reported and enforced. Both pages in the browser.

## Left for later

Security levels (P7), holders from custom fields, choosing another default scheme, and
moving cards on the board for people who may only move issues they report or are
assigned: the board asks for the project's permissions once, so they use the issue page.
