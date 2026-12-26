# L8: Groups and signing out with more providers

Issue: [#156](https://github.com/occupysaas/gidora/issues/156), left open by [#42](https://github.com/occupysaas/gidora/issues/42)

- **Track:** L, Single sign-on
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Read groups from the userinfo endpoint, and from a claim inside another claim.
- Signing out of Gidora can sign out at the provider too.
- CI checks groups against zeroauthy.

## Out of scope

- Signing out of other apps.

## Code areas

- `internal/auth`
- `compat/`, `docs/single-sign-on.md`

## Decisions needed

- Whether signing out at the provider is a choice for administrators or for each person.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/l8-provider-groups-signout.md`.
3. Work on a branch named `l8-provider-groups-signout`. The pull request says `Closes #156`.
