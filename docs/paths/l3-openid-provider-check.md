# L3: Check with zeroauthy, and a setup guide

Issue: [#92](https://github.com/occupysaas/gidora/issues/92), part of [#42](https://github.com/occupysaas/gidora/issues/42)

- **Track:** L, Single sign-on
- **Size:** Medium
- **Needs:** [L2](l2-openid-pages.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- CI signs in through a real [zeroauthy](https://github.com/occupysaas/zeroauthy) container, as someone with a verified address and as someone without.
- A guide to set up zeroauthy, and what any other provider needs. It warns that some providers can mark every address as verified.
- How to trust a provider's own certificate authority.

## Out of scope

- Testing every provider.

## Code areas

- `compat/`, `.github/workflows/ci.yml`
- `docs/`

## Decisions needed

- Which other provider to test, if any.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/l3-openid-provider-check.md`, and get the maintainer's
   agreement before building.
3. Work on a branch named `l3-openid-provider-check`. The pull request says `Closes #92`.
