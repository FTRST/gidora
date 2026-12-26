# P4: Roles that administrators define

Issue: [#73](https://github.com/occupysaas/gidora/issues/73), part of [#34](https://github.com/occupysaas/gidora/issues/34)

- **Track:** P, Projects and people
- **Size:** Medium
- **Needs:** [P3](p3-named-permissions.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Server administrators create, rename and delete roles, and choose what each allows.
- Projects give these roles to their members. A role in use can't be deleted without choosing another.
- A project always has someone who can administer it.

## Out of scope

- Different permissions for the same role in different projects (P6).

## Code areas

- `internal/access`, `internal/projects/roles.go`
- `web/src/people`, `web/src/projects`
- migrations

## Decisions needed

- Whether someone can have several roles in one project.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/p4-custom-roles.md`, and get the maintainer's
   agreement before building.
3. Work on a branch named `p4-custom-roles`. The pull request says `Closes #73`.
