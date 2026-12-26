# P5: Groups that administrators manage

Issue: [#75](https://github.com/occupysaas/gidora/issues/75), part of [#34](https://github.com/occupysaas/gidora/issues/34)

- **Track:** P, Projects and people
- **Size:** Medium
- **Needs:** [P3](p3-named-permissions.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Create, rename and delete groups and change who is in them, on a page and through the documented operations.
- A group can have a role in a project. Everyone in it gets the role, and loses it on leaving the group.
- Members see whether they have a role directly or through a group.

## Out of scope

- Groups from an identity provider (L5).

## Code areas

- `internal/users`, `internal/access`
- `web/src/people`
- migrations

## Decisions needed

- What happens when someone has one role directly and another through a group.
- Who can see a group's members.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/p5-groups.md`, and get the maintainer's
   agreement before building.
3. Work on a branch named `p5-groups`. The pull request says `Closes #75`.
