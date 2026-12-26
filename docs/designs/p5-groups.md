# P5 Groups that administrators manage

Issue [#75](https://github.com/occupysaas/gidora/issues/75)

## Why

Giving each new colleague a role in each project takes many steps, and taking the
roles away again is easy to forget. A group does both in one step.

## Decisions

**Roles add up.** Someone with a role of their own and another through a group can
do whatever either allows. Letting one of them win would need an order of roles,
which custom roles don't have. A group cannot take permissions away. To see why
someone has access, the project lists each role with the group it comes through.

**Only server administrators see who is in a group.** Everyone signed in can see
the names, as before, because project administrators need them to choose one.
Members of a project see each other, so a project shows which of them are there
through which group. A project administrator can therefore learn who is in a group
by giving it a role. People already on the project can see that it was added.

A group has one role per project, like a person. Giving it another replaces the
first. The lead keeps a role of their own, so a change to a group can never leave
a project without an administrator.

The built-in groups get fixed rows and can have roles too. Giving `gidora-users`
the role Viewer opens a project to everyone with an account. Their members still
follow from the accounts and cannot be edited.

Inactive people are in no group. They are still listed for administrators, and
are back in their groups when their account is active again.

One database view holds every role that someone has, and all questions about access
read it. Changing a group locks it, and a change that depends on a role through a
group waits for that lock. The order is project, groups, roles.

`removeGroup` accepts a group to swap with but only checks that it exists.
The documentation says that comments and work logs limited to the old group move
to it, and Gidora has none of those. Roles don't move.

## What changes

The documented operations to create and delete groups and to change who is in them,
an own operation to rename one, since there is no documented one, Groups next to
Roles in People, and groups in the project settings.

## Tests

Access through a group, joining, leaving, deleting, roles that add up, hidden
projects, built-in groups, inactive people, role deletion, and both pages.

## Left for later

Groups from the identity provider (L5), groups in permission schemes (P6),
groups inside groups and `membersOf()` in searches.
