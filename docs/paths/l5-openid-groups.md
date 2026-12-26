# L5: Groups from the identity provider

Issue: [#94](https://github.com/occupysaas/gidora/issues/94), part of [#42](https://github.com/occupysaas/gidora/issues/42)

- **Track:** L, Single sign-on
- **Size:** Medium
- **Needs:** [L4](l4-openid-accounts.md), [P5](p5-groups.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Map the provider's groups to groups in Gidora, updated each time someone signs in.
- Groups that come from the provider can't be edited by hand.
- Server administrators can come from a group, but the last one can't be lost that way.

## Out of scope

- SCIM.

## Code areas

- `internal/auth`, `internal/users`
- `web/src/people`

## Decisions needed

- Which claim holds the groups, and its format.
- How soon a removed person loses access, since sessions last.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/l5-openid-groups.md`, and get the maintainer's
   agreement before building.
3. Work on a branch named `l5-openid-groups`. The pull request says `Closes #94`.
