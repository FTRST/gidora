# P6: Permission schemes

Issue: [#76](https://github.com/occupysaas/gidora/issues/76), part of [#34](https://github.com/occupysaas/gidora/issues/34)

- **Track:** P, Projects and people
- **Size:** Large
- **Needs:** [P4](p4-custom-roles.md), [P5](p5-groups.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A scheme says who has each permission: roles, groups, single people, the lead, the reporter or the assignee.
- Several projects can share a scheme. Existing projects get one that allows the same as before.
- Pages and the documented operations to manage schemes, and a way to see why someone has a permission.

## Out of scope

- Hiding single issues (P7).

## Code areas

- `internal/access`
- `web/src/projects`
- migrations

## Decisions needed

- Which kinds of holder to start with.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/p6-permission-schemes.md`, and get the maintainer's
   agreement before building.
3. Work on a branch named `p6-permission-schemes`. The pull request says `Closes #76`.
